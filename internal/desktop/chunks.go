package desktop

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"yaolink.local/desktop/internal/platform"
)

const blockSize = 8 << 20

var secretID = regexp.MustCompile("^[0-9a-f]{48}$")

func (h *hub) chunk(w http.ResponseWriter, r *http.Request, peer string, local bool, action string) {
	fail := func(code int, msg string) { h.Unlock(); bad(w, code, msg) }
	if !h.enabled(peer, "file") {
		fail(403, "没有文件互传权限")
		return
	}
	hdr := r.Header.Get
	code := hdr("X-Resume")
	total, e := strconv.ParseInt(hdr("X-Size"), 10, 64)
	if !secretID.MatchString(code) || e != nil || total < 0 {
		fail(400, "文件参数有误")
		return
	}
	name, e := url.PathUnescape(hdr("X-Name"))
	if e != nil || len(name) > 768 || name == "" {
		fail(400, "文件名无效")
		return
	}
	name = safeName(name)
	if !filepath.IsLocal(name) || strings.ContainsAny(name, "/\\") {
		fail(400, "文件名无效")
		return
	}
	dir := h.Exchange.dir
	group, rel := "", ""
	expected := 0
	if local {
		cache, err := os.UserCacheDir()
		if err != nil {
			fail(500, "缓存目录不可用")
			return
		}
		dir = filepath.Join(cache, "YaoLink", "Outgoing")
		group = hdr("X-Group")
		if group != "" {
			expected, _ = strconv.Atoi(hdr("X-Count"))
			if expected < 1 || expected > maxEntries {
				fail(400, "每个文件夹最多 20000 个文件")
				return
			}
			rel, e = url.PathUnescape(hdr("X-Relative"))
			parts := strings.Split(rel, "/")
			if !secretID.MatchString(group) || e != nil || len(rel) > 2400 || len(parts) < 2 || len(parts) > 128 {
				fail(400, "文件夹参数有误")
				return
			}
			for _, s := range parts {
				if s == "" || safeName(s) != s || !filepath.IsLocal(s) {
					fail(400, "文件夹包含不支持的名称")
					return
				}
			}
		}
	}
	if dir == "" {
		fail(400, "请先在电脑设置保存目录")
		return
	}
	ref := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%t|%s|%s|%d|%s|%s", local, code, name, total, hdr("X-Stamp"), rel))))
	var folder *parcel
	for _, p := range h.Exchange.items {
		if p.Peer != peer {
			continue
		}
		if p.ref == ref {
			h.Unlock()
			out(w, map[string]any{"offset": total, "done": true})
			return
		}
		if group != "" && p.group == group && p.Mode == "cache" {
			folder = p
			for _, v := range p.sources {
				if v.name == rel {
					h.Unlock()
					out(w, map[string]any{"offset": total, "done": true})
					return
				}
			}
		}
	}
	if h.Exchange.tasks == nil {
		h.Exchange.tasks = map[string]bool{}
	}
	if h.Exchange.tasks[ref] || h.Exchange.active >= 4 || (folder == nil && len(h.Exchange.items) >= 512) || (folder != nil && folder.Count >= maxEntries) {
		fail(429, "传输繁忙或列表已满，请稍后再试")
		return
	}
	h.Exchange.tasks[ref] = true
	h.Exchange.active++
	h.Unlock()
	defer func() { h.Lock(); h.Exchange.active--; delete(h.Exchange.tasks, ref); h.Unlock() }()
	if err := os.MkdirAll(dir, 0700); err != nil {
		bad(w, 500, "无法创建接收目录")
		return
	}
	file := filepath.Join(dir, ".yaolink-"+ref+".part")
	at := int64(0)
	if fi, err := os.Lstat(file); err == nil {
		if !fi.Mode().IsRegular() || platform.IsLink(file, fi) {
			bad(w, 409, "无效的断点文件")
			return
		}
		at = fi.Size()
		// The last piece is resent unless it was committed and renamed.
		if at > total {
			bad(w, 409, "断点长度异常")
			return
		}
		if at == total && at > 0 {
			at--
		}
		at -= at % blockSize
	} else if !os.IsNotExist(err) {
		bad(w, 500, "断点文件不可读")
		return
	}
	if remaining, err := platform.DiskFree(dir); err != nil || uint64(total-at)+(128<<20) > remaining {
		bad(w, 507, "磁盘可用空间不足，需额外保留 128 MiB，或目标磁盘不可用")
		return
	}
	if action == "offset" {
		out(w, map[string]any{"offset": at})
		return
	}
	start, e := strconv.ParseInt(hdr("X-Offset"), 10, 64)
	if e != nil || start != at || r.ContentLength != min(int64(blockSize), total-at) {
		bad(w, 409, "分块偏移已变化，请继续传输")
		return
	}
	until := time.Now().Add(10 * time.Minute)
	ctl := http.NewResponseController(w)
	ctl.SetReadDeadline(until)
	ctl.SetWriteDeadline(until)
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		bad(w, 500, "无法写入目标目录")
		return
	}
	if err = f.Truncate(at); err == nil {
		_, err = f.Seek(at, 0)
	}
	var n int64
	if err == nil {
		n, err = io.CopyBuffer(f, io.LimitReader(r.Body, r.ContentLength), make([]byte, 128<<10))
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil || n != r.ContentLength {
		f.Truncate(at)
		f.Close()
		bad(w, 409, "分块未写完，请重试")
		return
	}
	if f.Close() != nil {
		bad(w, 500, "写入失败")
		return
	}
	h.Lock()
	if !h.enabled(peer, "file") {
		fail(403, "设备授权已撤销")
		return
	}
	if at+n < total {
		if h.PendingBlocks == nil {
			h.PendingBlocks = make(map[string]time.Time)
		}
		h.recentlyReceiving()
		h.PendingBlocks[ref] = time.Now().Add(15 * time.Second)
		h.Unlock()
		out(w, map[string]any{"offset": at + n})
		return
	}
	if folder != nil && folder.Until == 0 {
		fail(409, "已取消分享")
		return
	}
	currentName := name
	var dest string
	if local {
		dest = filepath.Join(dir, "sent-"+token()+".data")
	} else {
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		for i := 1; i <= 10000; i++ {
			if i > 1 {
				currentName = fmt.Sprintf("%s (%d)%s", base, i, ext)
			}
			dest = filepath.Join(dir, currentName)
			if _, e := os.Lstat(dest); os.IsNotExist(e) {
				break
			}
		}
	}
	if platform.MoveExclusive(file, dest) != nil {
		fail(500, "无法保存文件，请检查文件名、磁盘和权限")
		return
	}
	st, err := os.Stat(dest)
	if err != nil {
		fail(500, "无法读取已保存的文件")
		return
	}
	mode := "saved"
	if local {
		mode = "cache"
	}
	if folder == nil {
		folder = &parcel{ID: token(), Name: currentName, FromPC: local, Peer: peer, Kind: "file", Mode: mode, hold: !local, Created: time.Now().Unix(), group: group, Expected: expected}
		if group != "" {
			folder.Name = strings.Split(rel, "/")[0] + ".zip"
		} else {
			folder.ref = ref
		}
		h.Exchange.items = append(h.Exchange.items, folder)
	}
	folder.Until = time.Now().Add(shareTime).Unix()
	folder.Size += total
	if group != "" {
		folder.Count++
	} else {
		rel = currentName
	}
	delete(h.PendingBlocks, ref)
	folder.sources = append(folder.sources, sourceFile{dest, rel, st})
	h.Unlock()
	out(w, map[string]any{"offset": total, "done": true, "name": currentName})
}
