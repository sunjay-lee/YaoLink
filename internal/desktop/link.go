package desktop

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"yaolink.local/desktop/internal/platform"
)

const fileLimit = 256 << 20
const clipLimit = 12 << 20
const noteLimit = 16 << 10
const lifetime = 30 * time.Minute

type parcel struct {
	Mode       string
	Count      int
	Expected   int
	Created    int64
	sources    []sourceFile
	hold       bool
	group, ref string
	links      []downloadGrant

	ID, Peer, Kind, Name, Note, Type string
	FromPC                           bool
	Size                             int64
	Until                            int64
	path, ticket                     string
	ticketUntil                      time.Time
}
type exchange struct {
	dir   string
	tasks map[string]bool

	items    []*parcel
	active   int
	reserved int64
}

func validQuery(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 80 && strings.IndexFunc(s, unicode.IsControl) < 0
}
func safeName(s string) string {
	s = strings.Map(func(c rune) rune {
		if strings.ContainsRune("/\\:*?\"<>|", c) || unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return '_'
		}
		return c
	}, s)
	s = strings.Trim(s, " .")
	if s == "" || utf8.RuneCountInString(s) > 195 {
		return "YaoLink-file.bin"
	}
	return s
}
func (h *hub) byID(id string) (string, device) {
	for k, v := range h.Devices {
		if v.ID == id {
			return k, v
		}
	}
	return "", device{}
}
func (h *hub) enabled(id, kind string) bool {
	k, d := h.byID(id)
	if k == "" {
		return false
	}
	switch kind {
	case "file":
		return d.Files && h.Options.Files
	case "image", "text":
		return d.Clipboard && h.Options.Clipboard
	}
	return false
}

// Only generated temporary paths are opened or removed. Names are metadata.
func (h *hub) discard(keep func(*parcel) bool) {
	kept := h.Exchange.items[:0]
	for _, p := range h.Exchange.items {
		if keep(p) {
			kept = append(kept, p)
			continue
		}
		if !p.hold {
			if p.path != "" {
				os.Remove(p.path)
			}
			for _, s := range p.sources {
				os.Remove(s.path)
			}
		}
		p.Until = 0
		p.ticket = ""
		p.Note = ""
	}
	clear(h.Exchange.items[len(kept):])
	h.Exchange.items = kept
}
func (h *hub) clearTransfers(id string) {
	h.discard(func(p *parcel) bool { return id != "" && p.Peer != id })
}
func (h *hub) pruneTransfers() {
	now := time.Now().Unix()
	h.discard(func(p *parcel) bool { return p.Until > now && h.enabled(p.Peer, p.Kind) })
}
func (h *hub) expireTransfers() {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for range tick.C {
		h.Lock()
		h.pruneTransfers()
		h.Unlock()
	}
}
func (h *hub) link(w http.ResponseWriter, r *http.Request, n *network) {
	local := n == nil
	action := strings.TrimPrefix(r.URL.Path, "/link/")
	q := r.URL.Query()
	peer := q.Get("peer")
	h.Lock()
	if !local && n.IP != h.Current.IP {
		h.Unlock()
		bad(w, 403, "连接已停止")
		return
	}
	h.pruneTransfers()
	if h.powerBusy() && action != "list" && action != "delete" {
		h.Unlock()
		bad(w, 409, "正在处理电源请求，请稍后再传输")
		return
	}
	if h.Stopping {
		h.Unlock()
		bad(w, 503, "正在退出")
		return
	}
	if !local && (action == "take" || action == "claim") {
		var found *parcel
		token := r.Header.Get("X-Ticket")
		for _, p := range h.Exchange.items {
			if len(token) == 48 && p.ticket == token && p.FromPC && p.Kind == "file" && time.Now().Before(p.ticketUntil) {
				found = p
				break
			}
		}
		if found == nil {
			h.Unlock()
			bad(w, 410, "下载码已使用或过期")
			return
		}
		found.ticket = ""
		if action == "claim" {
			h.issueDownload(w, r, found)
			return
		}
		h.deliver(w, found)
		return
	}
	if !local {
		d, ok := h.Devices[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if !ok || d.App != (r.TLS != nil) {
			h.Unlock()
			bad(w, 401, "请重新配对")
			return
		}
		peer = d.ID
	}
	k, d := h.byID(peer)
	if k == "" {
		h.Unlock()
		bad(w, 403, "请选择已配对的设备")
		return
	}
	switch action {
	case "grant":
		if !local {
			h.Unlock()
			bad(w, 403, "仅电脑可设置")
			return
		}
		var x struct{ Files, Clipboard bool }
		if !decode(w, r, &x) {
			h.Unlock()
			return
		}
		d.Files = x.Files && h.Options.Files
		d.Clipboard = x.Clipboard && h.Options.Clipboard
		if h.rememberGrant(d) != nil {
			h.Unlock()
			bad(w, 500, "无法保存授权")
			return
		}
		h.Devices[k] = d
		h.pruneTransfers()
		h.Unlock()
		out(w, d)
		return
	case "list":
		values := []parcel{}
		for _, p := range h.Exchange.items {
			if p.Peer == peer && (local || p.Count >= p.Expected) {
				values = append(values, *p)
			}
		}
		h.Unlock()
		out(w, values)
		return
	case "offset", "chunk":
		h.chunk(w, r, peer, local, action)
		return
	case "send":
		h.receive(w, r, peer, local)
		return
	}
	var item *parcel
	for _, p := range h.Exchange.items {
		if p.Peer == peer && p.ID == q.Get("id") {
			item = p
			break
		}
	}
	if item == nil || (item.Count < item.Expected && (!local || action != "delete")) {
		h.Unlock()
		bad(w, 404, "内容已失效")
		return
	}
	switch action {
	case "location":
		if local && item.Mode == "saved" && len(item.sources) == 1 {
			dir := filepath.Dir(item.sources[0].path)
			h.Unlock()
			if info, e := os.Stat(dir); e != nil || !info.IsDir() {
				bad(w, 409, "接收目录已移动")
				return
			}
			platform.Open(dir)
			out(w, true)
			return
		}
	case "url":
		h.issueDownload(w, r, item)
		return
	case "get":
		h.deliver(w, item)
		return
	case "delete":
		h.discard(func(p *parcel) bool { return p != item })
		h.Unlock()
		out(w, true)
		return
	case "qr":
		if local && item.FromPC && item.Kind == "file" {
			if h.LAN != nil && h.Browser == nil {
				h.Unlock()
				bad(w, 409, "下载码需要开启 Web 兼容访问")
				return
			}
			item.ticket = token()
			item.ticketUntil = time.Now().Add(5 * time.Minute)
			ip, code := h.Current.IP, item.ticket
			h.Unlock()
			out(w, qrData(ip, "file="+code))
			return
		}
	}
	h.Unlock()
	bad(w, 403, "操作不可用")
}

// receive and deliver enter with the hub locked, and release it before streaming.
func (h *hub) receive(w http.ResponseWriter, r *http.Request, peer string, local bool) {
	kind := r.URL.Query().Get("kind")
	fail := func(code int, msg string) { h.Unlock(); bad(w, code, msg) }
	if !h.enabled(peer, kind) {
		fail(403, "请先在电脑端为这台设备授权")
		return
	}
	size := r.ContentLength
	limit := int64(fileLimit)
	if kind == "text" {
		limit = noteLimit
	} else if kind == "image" {
		limit = clipLimit
	}
	if size < 0 || size > limit {
		fail(413, "超过大小上限或长度未知")
		return
	}
	total := h.Exchange.reserved
	for _, p := range h.Exchange.items {
		if p.Mode == "" {
			total += p.Size
		}
	}
	if total+size > 1<<30 || len(h.Exchange.items)+h.Exchange.active >= 512 || h.Exchange.active >= 4 {
		fail(429, "暂存区已满或传输繁忙，请稍后再试或删除旧内容")
		return
	}
	name, _ := url.PathUnescape(r.Header.Get("X-Name"))
	p := &parcel{ID: token(), Peer: peer, FromPC: local, Kind: kind, Size: size, Name: safeName(name)}
	h.Exchange.reserved += size
	h.Exchange.active++
	h.Unlock()
	ctl := http.NewResponseController(w)
	until := time.Now().Add(15 * time.Minute)
	ctl.SetReadDeadline(until)
	ctl.SetWriteDeadline(until)
	e := writeParcel(p, io.LimitReader(r.Body, size+1))
	h.Lock()
	h.Exchange.reserved -= size
	h.Exchange.active--
	if e != nil || !h.enabled(peer, kind) || r.Context().Err() != nil {
		if !p.hold {
			if p.path != "" {
				os.Remove(p.path)
			}
			for _, s := range p.sources {
				os.Remove(s.path)
			}
		}
		fail(409, "传输失败，请检查文件类型、磁盘空间及授权")
		return
	}
	p.Created = time.Now().Unix()
	p.Until = time.Now().Add(lifetime).Unix()
	h.Exchange.items = append(h.Exchange.items, p)
	id := p.ID
	h.Unlock()
	out(w, map[string]string{"id": id})
}
func writeParcel(p *parcel, r io.Reader) error {
	invalid := errors.New("invalid transfer")
	if p.Kind == "text" {
		b, e := io.ReadAll(r)
		if e != nil || int64(len(b)) != p.Size || !utf8.Valid(b) || len(b) == 0 {
			return invalid
		}
		p.Note = string(b)
		return nil
	}
	f, e := os.CreateTemp("", "YaoLink-*.tmp")
	if e != nil {
		return e
	}
	p.path = f.Name()
	count, e := io.Copy(f, r)
	if e != nil || count != p.Size {
		f.Close()
		return invalid
	}
	if p.Kind == "image" {
		var b [512]byte
		n, _ := f.ReadAt(b[:], 0)
		p.Type = http.DetectContentType(b[:n])
		switch p.Type {
		case "image/png", "image/jpeg", "image/webp", "image/gif":
		default:
			f.Close()
			return invalid
		}
	}
	return f.Close()
}
func (h *hub) deliver(w http.ResponseWriter, p *parcel) {
	if p.Mode != "" {
		h.Unlock()
		bad(w, 409, "请通过下载链接获取大文件")
		return
	}
	f, e := os.Open(p.path)
	name := p.Name
	h.Streams++
	defer h.endStream()
	h.Unlock()
	if e != nil {
		bad(w, 410, "文件已失效")
		return
	}
	defer func() {
		f.Close()
		h.Lock()
		if p.Until == 0 && !p.hold {
			os.Remove(p.path)
		}
		h.Unlock()
	}()
	w.Header().Set("Content-Length", strconv.FormatInt(p.Size, 10))
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(15 * time.Minute))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Name", url.PathEscape(name))
	w.WriteHeader(200)
	io.Copy(w, f)
}
