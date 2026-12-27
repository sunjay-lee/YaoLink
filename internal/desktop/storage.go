package desktop

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"yaolink.local/desktop/internal/platform"
)

const shareTime = 24 * time.Hour
const maxEntries = 20000

type sourceFile struct {
	path, name string
	stat       fs.FileInfo
}
type downloadGrant struct {
	secret, ip string
	app        bool
}

func storagePath() string { return filepath.Join(filepath.Dir(configPath()), "inbox.txt") }
func (h *hub) loadStorage() {
	b, _ := os.ReadFile(storagePath())
	if filepath.IsAbs(string(b)) {
		h.Exchange.dir = string(b)
	} else if home, err := os.UserHomeDir(); err == nil {
		h.Exchange.dir = filepath.Join(home, "Downloads", "YaoLink")
	}
}
func cleanDir(dir string) (string, error) {
	dir = filepath.Clean(strings.Trim(strings.TrimSpace(dir), "\""))
	if !filepath.IsAbs(dir) || strings.HasPrefix(dir, `\\`) || filepath.Dir(dir) == dir {
		return "", errors.New("请选择本机磁盘下的专用文件夹")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	return filepath.EvalSymlinks(dir)
}
func (h *hub) storage(w http.ResponseWriter, r *http.Request) {
	http.NewResponseController(w).SetWriteDeadline(time.Time{})
	var arg struct{ Dir, ID, Path string }
	if !decode(w, r, &arg) {
		return
	}
	h.Lock()
	dir := h.Exchange.dir
	_, dev := h.byID(arg.ID)
	ok := h.enabled(arg.ID, "file")
	h.Unlock()
	switch r.URL.Path {
	case "/storage/dir":
	case "/storage/open":
		path, err := cleanDir(dir)
		if err != nil {
			bad(w, 400, "无法打开接收目录")
			return
		}
		platform.Open(path)
	case "/storage/browse":
		v := platform.PickDir()
		if v != "" {
			dir = v
		}
	case "/storage/save":
		path, e := cleanDir(arg.Dir)
		if e != nil {
			bad(w, 400, "无效目录，请使用本机磁盘中的文件夹")
			return
		}
		probe, e := os.CreateTemp(path, ".yaolink-check-*")
		if e != nil {
			bad(w, 400, "目录不可写")
			return
		}
		probe.Close()
		os.Remove(probe.Name())
		h.Lock()
		if h.Exchange.active != 0 {
			h.Unlock()
			bad(w, 409, "正在接收，请完成后更改")
			return
		}
		cfg := storagePath()
		e = os.MkdirAll(filepath.Dir(cfg), 0700)
		if e == nil {
			e = os.WriteFile(cfg+".tmp", []byte(path), 0600)
		}
		if e == nil {
			e = os.Rename(cfg+".tmp", cfg)
		}
		if e == nil {
			h.Exchange.dir = path
			dir = path
		}
		h.Unlock()
		if e != nil {
			bad(w, 500, "无法保存设置")
			return
		}
	case "/storage/drop", "/storage/share":
		if !ok {
			bad(w, 403, "请先选择手机并授予文件权限")
			return
		}
		paths := []string{strings.Trim(strings.TrimSpace(arg.Path), "\"")}
		if r.URL.Path == "/storage/drop" {
			channel := "Web"
			if dev.App {
				channel = "App"
			}
			paths = platform.DropPaths(channel + " · " + dev.IP + " · " + dev.ID[6:])
		}
		if len(paths) == 0 {
			bad(w, 409, "已取消或拖放窗口已打开")
			return
		}
		if len(paths) > 128 {
			bad(w, 400, "一次最多拖入 128 个项目")
			return
		}
		h.Lock()
		if h.powerBusy() || h.Stopping {
			h.Unlock()
			bad(w, 409, "电脑正在处理电源请求或退出")
			return
		}
		h.Streams++
		h.Unlock()
		defer h.endStream()
		var items []*parcel
		for _, path := range paths {
			p, err := directItem(path, arg.ID)
			if err != nil {
				bad(w, 400, "无法共享 "+filepath.Base(path)+"，请检查文件、权限、链接或文件数量")
				return
			}
			items = append(items, p)
		}
		h.Lock()
		if !h.enabled(arg.ID, "file") || len(h.Exchange.items)+len(items) > 512 {
			h.Unlock()
			bad(w, 409, "授权失效或分享数量已满")
			return
		}
		h.Exchange.items = append(h.Exchange.items, items...)
		h.Unlock()
		out(w, len(items))
		return
	default:
		http.NotFound(w, r)
		return
	}
	out(w, dir)
}
func directItem(path, id string) (*parcel, error) {
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) || filepath.Dir(path) == path {
		return nil, fs.ErrInvalid
	}
	info, e := os.Lstat(path)
	if e != nil || (!info.Mode().IsRegular() && !info.IsDir()) || platform.IsLink(path, info) {
		return nil, fs.ErrInvalid
	}
	p := &parcel{ID: token(), Peer: id, Kind: "file", FromPC: true, Mode: "direct", hold: true, Name: safeName(info.Name()), Created: time.Now().Unix(), Until: time.Now().Add(shareTime).Unix()}
	if !info.IsDir() {
		p.sources = []sourceFile{{path, p.Name, info}}
		p.Size = info.Size()
		return p, nil
	}
	p.Name += ".zip"
	e = filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if len(p.sources) >= maxEntries {
			return errors.New("目录过大")
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		if platform.IsLink(file, st) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !st.Mode().IsRegular() && !st.IsDir() {
			return nil
		}
		name, err := filepath.Rel(filepath.Dir(path), file)
		if err != nil || !filepath.IsLocal(name) {
			return fs.ErrInvalid
		}
		if strings.Contains(name, "\\") && filepath.Separator != '\\' {
			return fs.ErrInvalid
		}
		name = filepath.ToSlash(name)
		if d.IsDir() {
			name += "/"
		} else {
			p.Size += st.Size()
			p.Count++
		}
		p.sources = append(p.sources, sourceFile{file, name, st})
		return nil
	})
	return p, e
}
func (h *hub) issueDownload(w http.ResponseWriter, r *http.Request, p *parcel) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	g := downloadGrant{token(), ip, r.TLS != nil}
	if len(p.links) >= 32 {
		p.links = p.links[1:]
	}
	p.links = append(p.links, g)
	h.Unlock()
	out(w, "/fetch/"+g.secret)
}
func (s sourceFile) checked() (*os.File, error) {
	f, e := os.Open(s.path)
	if e != nil {
		return nil, e
	}
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || !os.SameFile(info, s.stat) || !s.stat.ModTime().Equal(info.ModTime()) || s.stat.Size() != info.Size() {
		f.Close()
		return nil, fs.ErrInvalid
	}
	return f, nil
}
func (h *hub) download(w http.ResponseWriter, r *http.Request, ip string, lan *network) {
	key := strings.TrimPrefix(r.URL.Path, "/fetch/")
	h.Lock()
	h.pruneTransfers()
	var found *parcel
	if len(key) == 48 && (lan == nil || h.Current.IP == lan.IP) {
		paired := h.Devices[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		for _, p := range h.Exchange.items {
			if r.TLS != nil && (!paired.App || paired.ID != p.Peer) {
				continue
			}
			for _, g := range p.links {
				if g.ip == ip && g.secret == key && g.app == (r.TLS != nil) {
					found = p
					break
				}
			}
			if found != nil {
				break
			}
		}
	}
	if found == nil {
		h.Unlock()
		bad(w, 410, "下载链接已失效，请重新获取")
		return
	}
	if h.powerBusy() {
		h.Unlock()
		bad(w, 409, "正在处理电源请求，请稍后再下载")
		return
	}
	if h.Stopping {
		h.Unlock()
		bad(w, 503, "正在退出")
		return
	}
	p := *found
	h.Streams++
	defer h.endStream()
	h.Unlock()
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": p.Name}))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.NewResponseController(w).SetWriteDeadline(time.Time{})
	if p.Count != 0 || len(p.sources) > 0 && p.sources[0].stat.IsDir() {
		w.Header().Set("Content-Type", "application/zip")
		if r.Method == "HEAD" {
			return
		}
		if zipFolder(w, p.sources) != nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	var f *os.File
	var err error
	if len(p.sources) == 1 {
		f, err = p.sources[0].checked()
	} else {
		f, err = os.Open(p.path)
	}
	if err != nil {
		w.Header().Del("Content-Disposition")
		bad(w, 409, "文件已移动或修改，请重新分享")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		bad(w, 409, "文件不可用")
		return
	}
	w.Header().Set("ETag", `"`+p.ID+`"`)
	http.ServeContent(w, r, p.Name, info.ModTime(), f)
}
func (h *hub) endStream() { h.Lock(); h.Streams--; h.Unlock() }
func zipFolder(w io.Writer, list []sourceFile) error {
	zw := zip.NewWriter(w)
	buf := make([]byte, 128<<10)
	for _, src := range list {
		h := &zip.FileHeader{Name: src.name, Method: zip.Store, Modified: src.stat.ModTime()}
		h.SetMode(src.stat.Mode())
		dest, e := zw.CreateHeader(h)
		if e != nil {
			return e
		}
		if src.stat.IsDir() {
			continue
		}
		f, e := src.checked()
		if e != nil {
			return e
		}
		n, e := io.CopyBuffer(dest, io.LimitReader(f, src.stat.Size()), buf)
		f.Close()
		if e != nil {
			return e
		}
		if n != src.stat.Size() {
			return io.ErrUnexpectedEOF
		}
	}
	return zw.Close()
}
