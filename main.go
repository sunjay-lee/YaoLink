package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	qr "github.com/skip2/go-qrcode"
)

//go:embed web/admin.html web/admin.js web/icons.js web/licenses.txt web/link.js web/logo.svg web/phone.html web/phone.js web/ui.css
//go:embed extension/LICENSE extension/account.js extension/manifest.json extension/metadata.js extension/player.js extension/playlist.js extension/worker.js
var data embed.FS

const port = "39821"
const control = "127.0.0.1:" + port
const home = "http://" + control + "/"

type network struct {
	IP, Name string
	subnet   *net.IPNet
}
type device struct {
	Power            bool
	App              bool
	Name             string
	IP, ID           string
	Files, Clipboard bool
}
type state struct {
	TempCount, WatchCount                                    int
	WatchKnown                                               bool
	QueueMode                                                string
	QueueActive, QueuePrev                                   bool
	QueueRevision                                            uint64
	Standby                                                  bool
	ID                                                       string
	Title, Site, Media, PartTitle                            string
	Ready, ListCap, LibraryCap, FeedCap, ExploreCap, EndFull bool
	EndID, EndMedia, Notice                                  string
	Count                                                    int
	Paused, Muted, Full, CanFull                             bool
	Time, Duration, Volume, Rate                             float64
}
type command struct {
	Keys      []string `json:",omitempty"`
	Ticket    string   `json:",omitempty"`
	Start     string   `json:",omitempty"`
	Mode      string   `json:",omitempty"`
	Actor     string   `json:",omitempty"`
	Revision  uint64   `json:",omitempty"`
	requested []string

	ModeVersion                      uint64     `json:"-"`
	Move                             *queueMove `json:"-"`
	Position                         *int       `json:"-"` // set internally only, never from phone input
	ID, Action, Item, Source, Origin string
	Value                            float64
}
type answer struct {
	Error string
	Data  json.RawMessage
}
type pending struct {
	Cmd             command
	Key             string
	Reply           chan answer
	Until           time.Time
	Owner           string
	Triggered       bool
	Feature, Origin string
	Standby         bool
}
type agent struct {
	Version string
	Seen    time.Time
	Tabs    []state
	Queue   chan pending
	Waiting map[string]pending
}
type hub struct {
	StartupPrompt    sync.Mutex
	ExtDir, ExtError string
	Power            shutdownJob
	ShutdownPC       func() error
	Countdown        func(*hub, string)
	AtLogin          bool
	Advert           interface{ Shutdown() }
	Home             profile
	Pair             pairing
	Browser          *http.Server
	NetNote          string
	sync.Mutex
	Exchange      exchange
	Stopping      bool
	Restart       bool
	Streams       int
	PendingBlocks map[string]time.Time
	Options       options
	Shelves       map[string]*shelf
	LAN           *http.Server
	Current       network
	Code          string
	webQR         string
	Expiry        time.Time
	Attempts      int
	Devices       map[string]device
	Agents        map[string]*agent
	Quit          chan struct{}
}

func newHub() *hub {
	return &hub{ShutdownPC: shutdownPC, Countdown: countdownWindow, Options: defaults(), Shelves: map[string]*shelf{}, Agents: map[string]*agent{}, Devices: map[string]device{}, Quit: make(chan struct{}, 1)}
}
func token() string {
	var b [24]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}
func networks() []network {
	out := []network{}
	list, _ := net.Interfaces()
	for _, i := range list {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if ip, ok := a.(*net.IPNet); ok && ip.IP.To4() != nil && ip.IP.IsPrivate() {
				out = append(out, network{ip.IP.String(), i.Name, ip})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.HasPrefix(out[i].IP, "192.168.") && !strings.HasPrefix(out[j].IP, "192.168.")
	})
	return out
}
func (h *hub) rotate() {
	n, e := rand.Int(rand.Reader, big.NewInt(100000000))
	if e != nil {
		panic(e)
	}
	h.webQR = ""
	h.Code = fmt.Sprintf("%08d", n)
	h.Expiry = time.Now().Add(5 * time.Minute)
	h.Attempts = 0
}
func server(handler http.Handler) *http.Server {
	return &http.Server{Handler: handler, ReadTimeout: 6 * time.Second, ReadHeaderTimeout: 4 * time.Second, WriteTimeout: 13 * time.Second, IdleTimeout: 25 * time.Second, MaxHeaderBytes: 16384}
}
func (h *hub) startLAN(ip string) error {
	var n network
	for _, x := range networks() {
		if x.IP == ip {
			n = x
		}
	}
	if ip != "" && n.IP == "" {
		return errors.New("没有找到该网卡，请刷新页面")
	}
	h.cancelPowerLocked("连接变更，关机取消")
	if h.Advert != nil {
		go h.Advert.Shutdown()
		h.Advert = nil
	}
	if h.Browser != nil {
		old := h.Browser
		h.Browser = nil
		go old.Close()
	}
	if h.LAN != nil {
		old := h.LAN
		h.LAN = nil
		go old.Close()
	}
	h.Current = network{}
	h.clearTransfers("")
	h.Devices = map[string]device{}
	h.Shelves = map[string]*shelf{}
	h.Code, h.webQR = "", ""
	h.Pair = pairing{}
	h.NetNote = ""
	if ip == "" {
		return nil
	}
	conf, e := h.certificate(ip)
	if e != nil {
		return e
	}
	l, e := net.Listen("tcp4", ip+":"+securePort)
	if e != nil {
		return e
	}
	if h.Home.Web {
		if e = h.webStart(n); e != nil {
			h.NetNote = "App 已开启，Web 端口被占用。请关闭冲突程序后重新开启 Web。"
		}
	}
	s := server(h.appHandler(&n))
	h.Current = n
	h.LAN = s
	go s.Serve(tls.NewListener(l, conf))
	h.announce(n)
	return nil
}
func (h *hub) webStart(n network) error {
	l, e := net.Listen("tcp4", n.IP+":"+port)
	if e != nil {
		return e
	}
	s := server(h.handler(&n))
	h.Browser = s
	h.rotate()
	go s.Serve(l)
	return nil
}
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
			b, _ := data.ReadFile("web/" + file)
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
func (h *hub) tabs() ([]state, bool) {
	list := []state{}
	online := false
	for k, a := range h.Agents {
		if time.Since(a.Seen) > time.Minute {
			delete(h.Agents, k)
			continue
		}
		if time.Since(a.Seen) > 10*time.Second {
			continue
		}
		online = true
		list = append(list, a.Tabs...)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list, online
}
func (h *hub) admin(w http.ResponseWriter, r *http.Request) {
	var x struct {
		IP, ID   string
		Enabled  bool
		Features *options
	}
	if !decode(w, r, &x) {
		return
	}
	if r.URL.Path == "/startup" || r.URL.Path == "/startupToggle" {
		on, e := startupState()
		if e != nil {
			bad(w, 409, "无法读取当前用户启动项")
			return
		}
		if r.URL.Path == "/startupToggle" {
			if !h.StartupPrompt.TryLock() {
				bad(w, 409, "请先处理已打开的 Windows 确认窗口")
				return
			}
			defer h.StartupPrompt.Unlock()
			// Allow time for a person to read the native prompt. The server's
			// normal 13-second deadline would discard a late response.
			http.NewResponseController(w).SetWriteDeadline(time.Time{})
			prompt := "开启开机自启动？仅在当前用户登录后启动到托盘，按连接设置恢复局域网。"
			if on {
				prompt = "关闭当前用户的 YaoLink 开机自启动？"
			}
			if !confirmTray(0, prompt) {
				out(w, on)
				return
			}
			if r.Context().Err() != nil {
				return
			}
			if current, err := startupState(); err != nil || current != on {
				bad(w, 409, "自启动设置已变更，请重新检查")
				return
			}
			if e = setStartup(!on); e != nil {
				bad(w, 409, e.Error())
				return
			}
			on = !on
		}
		out(w, on)
		return
	}
	h.Lock()
	defer h.Unlock()
	switch r.URL.Path {
	case "/features":
		if x.Features == nil {
			bad(w, 400, "缺少功能设置")
			return
		}
		for k, d := range h.Home.Known {
			if (!x.Features.Files && d.Files) || (!x.Features.Clipboard && d.Clipboard) {
				d.Files = d.Files && x.Features.Files
				d.Clipboard = d.Clipboard && x.Features.Clipboard
				h.Home.Known[k] = d
				if h.saveHome() != nil {
					bad(w, 500, "无法保存授权")
					return
				}
			}
		}
		if err := h.saveOptions(*x.Features); err != nil {
			bad(w, 500, "功能设置保存失败")
			return
		}
	case "/start":
		if h.Exchange.active != 0 || h.Streams != 0 || h.recentlyReceiving() {
			bad(w, 409, "请先完成传输")
			return
		}
		old := h.Home
		if x.IP == "" {
			h.Home.Auto = false
		} else {
			found := false
			for _, n := range networks() {
				if n.IP == x.IP {
					found = true
					sig := adapter(n)
					if sig != h.Home.Adapter || x.IP != h.Home.IP {
						h.Home.Auto = false
					}
					h.Home.IP = x.IP
					h.Home.Adapter = sig
					break
				}
			}
			if !found {
				bad(w, 409, "所选网卡已失效")
				return
			}
		}
		if h.saveHome() != nil {
			h.Home = old
			bad(w, 500, "无法保存网卡")
			return
		}
		if err := h.startLAN(x.IP); err != nil {
			bad(w, 409, err.Error())
			return
		}
	case "/allowShutdown":
		if e := h.powerGrant(x.ID, x.Enabled); e != nil {
			bad(w, 409, e.Error())
			return
		}
	case "/cancelShutdown":
		if x.ID != "" && x.ID == h.Power.ID {
			h.cancelPowerLocked("电脑已取消关机")
		}
	case "/browserAtLogin":
		old := h.Home.OpenBili
		h.Home.OpenBili = x.Enabled
		if h.saveHome() != nil {
			h.Home.OpenBili = old
			bad(w, 500, "无法保存配置")
			return
		}
	case "/autoLAN":
		if x.Enabled && (h.LAN == nil || h.Home.Adapter == "") {
			bad(w, 409, "请先选择带网关的家庭网卡并开启连接")
			return
		}
		was := h.Home.Auto
		h.Home.Auto = x.Enabled
		if h.saveHome() != nil {
			h.Home.Auto = was
			bad(w, 500, "无法保存配置")
			return
		}
		h.NetNote = ""
	case "/compat":
		if x.Enabled != h.Home.Web {
			h.NetNote = ""
			if !x.Enabled && (h.Streams != 0 || h.Exchange.active != 0 || h.recentlyReceiving()) {
				bad(w, 409, "请先完成传输")
				return
			}
			if x.Enabled && h.LAN != nil {
				if e := h.webStart(h.Current); e != nil {
					bad(w, 409, e.Error())
					return
				}
			}
			h.Home.Web = x.Enabled
			if h.saveHome() != nil {
				h.Home.Web = !x.Enabled
				if x.Enabled && h.Browser != nil {
					go h.Browser.Close()
					h.Browser = nil
				}
				bad(w, 500, "无法保存配置")
				return
			}
			if !x.Enabled {
				if h.Browser != nil {
					go h.Browser.Close()
					h.Browser = nil
				}
				h.Code, h.webQR = "", ""
				// Also retire temporary Web download codes for shares sent to an App.
				for _, p := range h.Exchange.items {
					p.ticket = ""
					kept := p.links[:0]
					for _, g := range p.links {
						if g.app {
							kept = append(kept, g)
						}
					}
					p.links = kept
				}
				for k, d := range h.Devices {
					if !d.App {
						h.revoke(k)
					}
				}
			}
		}
	case "/invite":
		if h.LAN == nil {
			bad(w, 409, "请开启连接")
			return
		}
		h.Pair = pairing{Code: token(), Pin: h.Pair.Pin, End: time.Now().Add(120 * time.Second)}
	case "/approve", "/reject":
		if h.Pair.Request == "" || time.Now().After(h.Pair.End) || x.ID != h.Pair.Request[:8] {
			bad(w, 409, "配对已失效")
			return
		}
		if r.URL.Path == "/approve" {
			if _, ok := h.Home.Known[h.Pair.Request]; !ok {
				h.Home.Known[h.Pair.Request] = device{ID: token()[:10], Name: h.Pair.Name, App: true}
				if e := h.saveHome(); e != nil {
					delete(h.Home.Known, h.Pair.Request)
					bad(w, 500, "无法保存设备")
					return
				}
			}
		}
		h.Pair = pairing{Pin: h.Pair.Pin}
	case "/rotate":
		if h.Browser != nil {
			h.rotate()
		}
	case "/remove":
		if err := h.forget(x.ID); err != nil {
			bad(w, 500, "无法保存撤销记录")
			return
		}
	case "/export":
		dir, e := export()
		h.ExtDir = dir
		h.ExtError = ""
		if e != nil {
			bad(w, 500, e.Error())
			return
		}
		open(dir)
		out(w, dir)
		return
	case "/quit", "/restart":
		if err := h.stopLocked(r.URL.Path == "/restart"); err != nil {
			bad(w, 409, err.Error())
			return
		}
		out(w, true)
		return
	case "/status":
	default:
		http.NotFound(w, r)
		return
	}
	tabs, on := h.tabs()
	devices := []device{}
	for _, d := range h.Devices {
		devices = append(devices, d)
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	if h.Browser != nil && time.Now().After(h.Expiry) {
		h.rotate()
	}
	real, ready := 0, false
	for _, st := range tabs {
		if !st.Standby {
			real++
		}
	}
	for _, a := range h.Agents {
		if time.Since(a.Seen) < 10*time.Second && a.Version == "3.1.0" {
			ready = true
		}
	}
	info := map[string]any{"ready": ready, "features": h.Options, "nets": networks(), "ip": h.Current.IP, "online": on, "count": real, "devices": devices, "port": port}
	h.trustStatus(info)
	info["shutdown"] = h.powerInfo("")
	info["extPath"] = h.ExtDir
	info["extError"] = h.ExtError
	if h.Browser != nil && h.Attempts < 8 {
		info["code"] = h.Code
		info["ttl"] = int(time.Until(h.Expiry).Seconds())
		info["qr"] = h.webCodeImage()
	}
	out(w, info)
}

// Short-lived status-page cache. Rotation, address changes and Web shutdown
// clear the image together with the invite. Call with the hub locked.
func (h *hub) webCodeImage() string {
	if h.webQR == "" && h.Code != "" {
		h.webQR = qrData(h.Current.IP, h.Code)
	}
	return h.webQR
}
func qrData(ip, code string) string {
	png, _ := qr.Encode("http://"+ip+":"+port+"/#"+code, qr.Medium, -8)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

// Only a live, paired fullscreen command may request one local activation.
func (h *hub) consumeActivation(client, key string) bool {
	a := h.Agents[client]
	if a == nil {
		return false
	}
	p, ok := a.Waiting[key]
	if !ok || p.Triggered || p.Cmd.Action != "fullscreen" || p.Cmd.Value != 1 || time.Now().After(p.Until) {
		return false
	}
	if !h.permitted(p) {
		return false
	}
	p.Triggered = true
	a.Waiting[key] = p
	return true
}
func (h *hub) bridge(w http.ResponseWriter, r *http.Request) {
	var x struct {
		Client, Key, Error, Trigger, Version string
		Data                                 json.RawMessage
		Tabs                                 []state
	}
	if !decode(w, r, &x) {
		return
	}
	if len(x.Client) != 24 || strings.Contains(x.Client, "/") || len(x.Tabs) > 120 {
		bad(w, 400, "invalid")
		return
	}
	h.Lock()
	if x.Trigger != "" {
		defer h.Unlock()
		if !h.consumeActivation(x.Client, x.Trigger) {
			bad(w, 409, "全屏请求已失效，请重试")
			return
		}
		if err := activateFullscreen(); err != nil {
			out(w, map[string]string{"error": err.Error()})
			return
		}
		out(w, struct{}{})
		return
	}
	a := h.Agents[x.Client]
	if a == nil {
		a = &agent{Queue: make(chan pending, 12), Waiting: map[string]pending{}}
		h.Agents[x.Client] = a
	}
	for i := range x.Tabs {
		x.Tabs[i].ID = x.Client + "/" + x.Tabs[i].ID
	}
	a.Version = x.Version
	a.Seen = time.Now()
	a.Tabs = x.Tabs
	for k, p := range a.Waiting {
		if k == x.Key {
			p.Reply <- h.result(x.Client, p, x.Error, x.Data)
			delete(a.Waiting, k)
		} else if time.Now().After(p.Until) {
			delete(a.Waiting, k)
		}
	}
	for _, st := range a.Tabs {
		h.pump(a, st)
	}
	h.Unlock()
	timer := time.NewTimer(850 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case p := <-a.Queue:
			h.Lock()
			reason := ""
			if time.Now().After(p.Until) {
				reason = "浏览器正忙，本次操作未执行，请重试"
			} else if !h.permitted(p) {
				reason = "功能已关闭或设备已移除"
			}
			if reason != "" {
				if m := p.Cmd.Move; m != nil {
					if s := h.Shelves[x.Client+"/"+p.Cmd.ID]; s != nil && s.InFlight == m {
						s.InFlight = nil
						s.Notice = reason
					}
				}
				h.Unlock()
				p.Reply <- answer{Error: reason}
				continue
			}
			a.Waiting[p.Key] = p
			h.Unlock()
			out(w, map[string]any{"key": p.Key, "cmd": p.Cmd})
			return
		case <-timer.C:
			out(w, struct{}{})
			return
		case <-r.Context().Done():
			return
		}
	}
}
func (h *hub) send(w http.ResponseWriter, r *http.Request, t string) {
	var c command
	if !decode(w, r, &c) {
		return
	}
	h.Lock()
	if _, ok := h.Devices[t]; !ok {
		h.Unlock()
		bad(w, 401, "请重新配对")
		return
	}
	if !h.Options.allowed(c.Action) || (c.Action == "fullscreen" && c.Source != "" && !h.Options.Restore) || (c.ID == "system" && !h.Options.System) {
		h.Unlock()
		bad(w, 403, "该功能已在电脑端关闭")
		return
	}
	if c.ID == "system" {
		h.Unlock()
		key := map[string]byte{"toggle": 0xb3, "prev": 0xb1, "next": 0xb0, "up": 0xaf, "down": 0xae, "mute": 0xad, "stop": 0xb2}[c.Action]
		if key == 0 {
			bad(w, 400, "不支持此按键")
			return
		}
		if err := press(key); err != nil {
			bad(w, 503, err.Error())
			return
		}
		out(w, true)
		return
	}
	// Internal fields used by the bridge are always server generated.
	c.Actor = ""
	if len(c.Keys) > maxQueue || len(c.Ticket) > 64 || len(c.Mode) > 12 || len(c.Origin) > 48 {
		h.Unlock()
		bad(w, 400, "请求超出范围")
		return
	}
	valid := map[string]bool{"play": c.Source != "", "playlist": true, "pick": len(c.Item) > 0 && len(c.Item) <= 64 && len(c.Source) > 0 && len(c.Source) <= 64, "toggle": true, "next": true, "prev": true, "mute": true, "danmu": true, "fullscreen": c.Value == 0 || c.Value == 1, "seek": c.Value >= 0 && c.Value < 1e7, "skip": c.Value >= -120 && c.Value <= 120, "volume": c.Value >= 0 && c.Value <= 1, "rate": c.Value >= 0.25 && c.Value <= 4}
	extra := map[string]bool{
		"seriesStart": mediaKey.MatchString(c.Item) && mediaKey.MatchString(c.Start),
		"findSeries":  mediaKey.MatchString(c.Item), "groupAdd": mediaKey.MatchString(c.Item), "removeMany": len(c.Keys) > 0,
		"previewBatch": mediaKey.MatchString(c.Item), "batchStep": len(c.Ticket) == 48, "cancelBatch": len(c.Ticket) == 48, "moveDown": true,
		"watchQueue": c.Item == "", "watchView": true, "useTemp": true, "addLater": mediaKey.MatchString(c.Item), "playWatch": mediaKey.MatchString(c.Item),
		"search":     pageNumber(c.Value) && c.Value <= 50 && validQuery(c.Item),
		"recommend":  pageNumber(c.Value) && c.Item == "",
		"history":    pageNumber(c.Value) && ((c.Value == 1 && c.Item == "") || (c.Value > 1 && cursorKey.MatchString(c.Item))),
		"popular":    pageNumber(c.Value) && c.Item == "",
		"updates":    pageNumber(c.Value) && ((c.Value == 1 && c.Item == "") || (c.Value > 1 && cursorKey.MatchString(c.Item))),
		"ranking":    pageNumber(c.Value) && c.Value <= 5 && rankIDs[c.Item],
		"resumeItem": true, "restartItem": true,
		"folders": true, "favorites": folderKey.MatchString(c.Item) && pageNumber(c.Value), "later": pageNumber(c.Value), "openItem": true, "queue": true, "enqueue": true, "insert": true, "clear": true, "moveUp": true, "playQueued": true, "removeItem": true}
	if !valid[c.Action] && !extra[c.Action] {
		h.Unlock()
		bad(w, 400, "不支持的操作")
		return
	}
	id, tab, _ := strings.Cut(c.ID, "/")
	a := h.Agents[id]
	found := false
	var current state
	if a != nil && time.Since(a.Seen) < 10*time.Second {
		for _, s := range a.Tabs {
			if s.ID == c.ID {
				if c.Action == "pick" || c.Action == "playlist" {
					if s.Site != "哔哩哔哩" || !s.ListCap {
						h.Unlock()
						bad(w, 409, "请重新导出并加载 3.1.0 扩展，再刷新 B 站视频页")
						return
					}
				}
				if c.Source != "" && c.Source != s.Media {
					h.Unlock()
					bad(w, 409, "电脑上的视频已切换，请重新打开列表")
					return
				}
				if c.Action == "fullscreen" && !s.CanFull {
					h.Unlock()
					bad(w, 409, "请重新导出并加载 3.1.0 扩展，然后刷新视频页")
					return
				}
				current = s
				found = true
			}
		}
	}
	if !found {
		h.Unlock()
		bad(w, 409, "该标签页已断开，请重新选择")
		return
	}
	if current.Standby && (!h.Options.Standby || !h.Options.Advanced) {
		h.Unlock()
		bad(w, 403, "电脑端未允许无视频点播")
		return
	}
	queued := false
	if c.Action == "prev" || c.Action == "next" {
		if s := h.Shelves[c.ID]; s != nil {
			var why string
			queued, why = s.step(current, t, &c, h.Options)
			if why != "" {
				h.Unlock()
				bad(w, 409, why)
				return
			}
		}
	}
	if current.Standby && !extra[c.Action] && !queued {
		h.Unlock()
		bad(w, 403, "电脑端未允许无视频点播或播放器尚未就绪")
		return
	}
	feature, origin := "", ""
	if queued {
		feature, origin = "queue", c.Move.To.Origin
	} else if extra[c.Action] {
		if current.Site != "哔哩哔哩" || !current.LibraryCap || (current.Media != "" && !mediaKey.MatchString(current.Media)) {
			h.Unlock()
			bad(w, 409, "请在管理页导出 3.1.0 扩展，并在浏览器重新加载")
			return
		}
		if (c.Action == "updates" || c.Action == "watchQueue" || c.Action == "addLater" || groupAction(c.Action)) && (a.Version != "3.1.0" || !current.FeedCap) {
			h.Unlock()
			bad(w, 409, "请在电脑上重新加载 3.1.0 扩展，并刷新 B 站页面")
			return
		}
		if (c.Action == "search" || c.Action == "recommend") && !current.ExploreCap {
			h.Unlock()
			bad(w, 409, "请重新导出并加载 YaoLink 扩展，再刷新 B 站视频页")
			return
		}
		if (c.Action == "popular" || c.Action == "ranking" || c.Action == "history") && !current.FeedCap {
			h.Unlock()
			bad(w, 409, "请重新导出并加载 3.1.0 扩展，再刷新 B 站视频页")
			return
		}
		var done bool
		done, feature, origin = h.localCommand(w, &c, t, h.shelf(c.ID), current)
		if done {
			h.Unlock()
			return
		}
	}
	c.ID = tab
	// The extension serves a single tab request at a time. A list read may
	// already be in progress (5.3s network budget plus tab snapshots).
	// Only list reads may wait longer in the queue. Writes can need a read-back.
	dispatch, reply := 3*time.Second, 8500*time.Millisecond
	switch c.Action {
	case "addLater", "dropLater":
		reply = 13400 * time.Millisecond
		http.NewResponseController(w).SetWriteDeadline(time.Now().Add(14500 * time.Millisecond))
	case "findSeries", "reviewWatch", "watchQueue", "ranking", "updates", "popular", "recommend", "search", "folders", "favorites", "later", "history":
		dispatch, reply = 6800*time.Millisecond, 13400*time.Millisecond
		http.NewResponseController(w).SetWriteDeadline(time.Now().Add(14500 * time.Millisecond))
	}
	p := pending{Standby: current.Standby, Feature: feature, Origin: origin, Cmd: c, Key: token(), Reply: make(chan answer, 1), Until: time.Now().Add(dispatch), Owner: t}
	select {
	case a.Queue <- p:
		h.Unlock()
	default:
		if c.Move != nil {
			h.shelf(id + "/" + tab).InFlight = nil
		}
		h.Unlock()
		bad(w, 429, "操作过快")
		return
	}
	select {
	case msg := <-p.Reply:
		if msg.Error != "" {
			bad(w, 409, msg.Error)
			return
		}
		if len(msg.Data) > 0 {
			out(w, msg.Data)
		} else {
			out(w, true)
		}
	case <-time.After(reply):
		if c.Action == "addLater" || c.Action == "dropLater" {
			bad(w, 504, "操作结果未知，请刷新稍后再看核对")
			return
		}
		bad(w, 504, "浏览器未响应，请刷新视频页")
	case <-r.Context().Done():
	}
}

func (h *hub) recentlyReceiving() bool {
	now := time.Now()
	for id, until := range h.PendingBlocks {
		if !now.Before(until) {
			delete(h.PendingBlocks, id)
		}
	}
	return len(h.PendingBlocks) != 0
}

// The tray and the local management page share a single shutdown gate.
// Do not close a receiver, a download stream or the gap between two chunks.
func (h *hub) stopLocked(restart bool) error {
	if h.Stopping {
		return errors.New("程序正在退出")
	}
	if h.Exchange.active != 0 || h.Streams != 0 || h.recentlyReceiving() {
		return errors.New("有文件正在传输。请先完成或暂停传输，等 15 秒后再试。")
	}
	h.cancelPowerLocked("程序退出，关机取消")
	h.Stopping = true
	h.Restart = restart
	select {
	case h.Quit <- struct{}{}:
	default:
	}
	return nil
}
func main() {
	silent := len(os.Args) == 2 && os.Args[1] == "--tray"
	reconnect := ""
	if len(os.Args) == 2 && strings.HasPrefix(os.Args[1], "--reopen=") {
		reconnect = strings.TrimPrefix(os.Args[1], "--reopen=")
	}
	l, e := net.Listen("tcp4", control)
	if e != nil {
		if silent {
			return
		}
		if existing() {
			open(home)
		} else {
			alert("本机 39821 端口被占用，请关闭冲突程序后重试。")
		}
		return
	}
	h := newHub()
	h.loadOptions()
	h.loadStorage()
	h.AtLogin = silent
	h.ExtDir, e = export()
	if e != nil {
		h.ExtError = e.Error()
	}
	if e := h.loadHome(); e != nil {
		alert("无法读取此用户的 YaoLink 加密配置。请检查 home3.dat 和用户权限。")
		return
	}
	s := server(h.handler(nil))
	if reconnect != "" && !h.Home.Auto && h.matchNetwork(networks()) == reconnect {
		if e := h.startLAN(reconnect); e != nil {
			alert("未恢复原网卡，请在管理页手动开启连接。")
		}
	}
	go s.Serve(l)
	go h.expireTransfers()
	go h.watchHome()
	if !silent {
		go open(home)
	}
	runUI(h)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	s.Shutdown(ctx)
	h.Lock()
	h.clearTransfers("")
	if h.Advert != nil {
		go h.Advert.Shutdown()
	}
	ls, bs := h.LAN, h.Browser
	restart, ip := h.Restart, h.Current.IP
	h.Unlock()
	if ls != nil {
		ls.Close()
	}
	if bs != nil {
		bs.Close()
	}
	if restart {
		exe, e := os.Executable()
		if e == nil {
			child := exec.Command(exe, "--reopen="+ip)
			e = child.Start()
			if e == nil {
				_ = child.Process.Release()
			}
		}
		if e != nil {
			alert("重启失败，请重新打开 YaoLink.exe。")
		}
	}
}
func existing() bool {
	cl := http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := cl.Get(home)
	if e != nil {
		return false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return strings.Contains(string(b), "YaoLink")
}
