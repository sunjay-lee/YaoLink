package desktop

import (
	"encoding/base64"
	"net/http"
	"sort"
	"time"

	qr "github.com/skip2/go-qrcode"

	"yaolink.local/desktop/internal/platform"
)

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
		IP, ID, Action string
		Enabled        bool
		Features       *options
	}
	if !decode(w, r, &x) {
		return
	}
	// No pairing material, passwords or private records enter this API.
	if r.URL.Path == "/unlockStatus" {
		out(w, platform.UnlockState())
		return
	}
	if r.URL.Path == "/unlockAction" {
		if !platform.ValidTask(x.Action, x.IP) {
			bad(w, 400, "不支持此操作或网卡地址")
			return
		}
		http.NewResponseController(w).SetWriteDeadline(time.Time{})
		if err := platform.RequestLoginTask(x.Action, x.IP); err != nil {
			bad(w, 409, err.Error())
			return
		}
		out(w, true)
		return
	}
	if r.URL.Path == "/startup" || r.URL.Path == "/startupToggle" {
		on, e := platform.StartupState()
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
			if !platform.ConfirmTray(0, prompt) {
				out(w, on)
				return
			}
			if r.Context().Err() != nil {
				return
			}
			if current, err := platform.StartupState(); err != nil || current != on {
				bad(w, 409, "自启动设置已变更，请重新检查")
				return
			}
			if e = platform.SetStartup(!on); e != nil {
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
					sig := platform.Adapter(n.Name, n.subnet)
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
	case "/allowShutdown", "/allowSession":
		if e := h.powerGrant(x.ID, x.Enabled, r.URL.Path == "/allowSession"); e != nil {
			bad(w, 409, e.Error())
			return
		}
	case "/cancelShutdown":
		if x.ID != "" && x.ID == h.Power.ID && h.Power.Action == "shutdown" {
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
		platform.Open(dir)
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
		if time.Since(a.Seen) < 10*time.Second && a.Version == "3.1.5" {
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
