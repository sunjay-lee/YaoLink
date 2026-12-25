package desktop

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"yaolink.local/desktop/ui"
)

func out(w http.ResponseWriter, j any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(j)
}
func bad(w http.ResponseWriter, code int, s string) { http.Error(w, s, code) }
func decode(w http.ResponseWriter, r *http.Request, x any) bool {
	limit := int64(65536)
	if r.URL.Path == "/bridge" && r.Host == control {
		limit = 3 << 20
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if d.Decode(x) != nil || d.Decode(&struct{}{}) != io.EOF {
		bad(w, 400, "请求格式有误")
		return false
	}
	return true
}
func (h *hub) handler(lan *network) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://*.hdslb.com https://*.biliimg.com; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
		peer, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(peer)
		host := control
		page := "admin"
		if lan == nil {
			if !ip.IsLoopback() {
				bad(w, 403, "仅本机")
				return
			}
		} else {
			host = lan.IP + ":" + port
			page = "phone"
			if !lan.subnet.Contains(ip) || !ip.IsPrivate() {
				bad(w, 403, "仅限同一私有子网")
				return
			}
		}
		if r.Host != host {
			bad(w, 403, "地址不匹配")
			return
		}
		path := r.URL.Path
		if (r.Method == "GET" || r.Method == "HEAD") && strings.HasPrefix(path, "/fetch/") {
			h.download(w, r, peer, lan)
			return
		}
		if r.Method == "GET" {
			file := map[string]string{"/": page + ".html", "/" + page + ".js": page + ".js", "/ui.css": "ui.css", "/icons.js": "icons.js", "/link.js": "link.js", "/logo.svg": "logo.svg", "/licenses.txt": "licenses.txt"}[path]
			if file == "" {
				http.NotFound(w, r)
				return
			}
			b, _ := ui.Files.ReadFile("web/" + file)
			w.Header().Set("Content-Type", map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css", ".svg": "image/svg+xml", ".txt": "text/plain; charset=utf-8"}[filepath.Ext(file)])
			w.Write(b)
			return
		}
		origin := r.Header.Get("Origin")
		bridge := lan == nil && path == "/bridge" && strings.HasPrefix(origin, "chrome-extension://")
		if r.Method != "POST" || r.Header.Get("X-Yao") != "1" || (!bridge && origin != "http://"+host) {
			bad(w, 403, "拒绝跨站请求")
			return
		}
		if bridge {
			h.bridge(w, r)
			return
		}
		if lan == nil && strings.HasPrefix(path, "/storage/") {
			h.storage(w, r)
			return
		}
		if strings.HasPrefix(path, "/link/") {
			h.link(w, r, lan)
			return
		}
		if lan == nil {
			h.admin(w, r)
			return
		}
		h.Lock()
		if h.Current.IP != lan.IP {
			h.Unlock()
			bad(w, 403, "已关闭")
			return
		}
		if path == "/pair" {
			defer h.Unlock()
			var x struct{ Code string }
			if !decode(w, r, &x) {
				return
			}
			if h.Attempts >= 8 || time.Now().After(h.Expiry) {
				bad(w, 429, "配对码已失效，请在电脑上刷新配对码")
				return
			}
			if x.Code != h.Code || len(x.Code) != 8 {
				h.Attempts++
				bad(w, 401, "配对码有误，请查看电脑上的最新号码")
				return
			}
			t := token()
			h.Devices[t] = device{IP: peer, ID: token()[:10]}
			h.rotate()
			out(w, map[string]string{"token": t})
			return
		}
		t := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if d, ok := h.Devices[t]; !ok || d.App != (r.TLS != nil) {
			h.Unlock()
			bad(w, 401, "请重新配对")
			return
		}
		switch path {
		case "/state":
			// A session follows the paired credential, never a matching LAN address.
			// Reflect a changed DHCP address in the desktop entry and file picker.
			if d := h.Devices[t]; !d.App && d.IP != peer {
				d.IP = peer
				h.Devices[t] = d
			}
			h.mobileState(w, t)
			h.Unlock()
		case "/leave":
			if err := h.forget(h.Devices[t].ID); err != nil {
				h.Unlock()
				bad(w, 500, "无法移除设备")
				return
			}
			h.Unlock()
			out(w, true)
		case "/cmd":
			h.Unlock()
			h.send(w, r, t)
		default:
			h.Unlock()
			http.NotFound(w, r)
		}
	})
}
