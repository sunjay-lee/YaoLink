package desktop

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"yaolink.local/desktop/internal/platform"
)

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
	h.cancelPowerLocked("程序退出，电源请求已取消")
	h.Stopping = true
	h.Restart = restart
	select {
	case h.Quit <- struct{}{}:
	default:
	}
	return nil
}

// Run starts the local service and runs the desktop event loop until quit or restart.
func Run() {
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
			platform.Open(home)
		} else {
			platform.Alert("本机 39821 端口被占用，请关闭冲突程序后重试。")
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
		platform.Alert("无法读取此用户的 YaoLink 加密配置。请检查 home3.dat 和用户权限。")
		return
	}
	s := server(h.handler(nil))
	if reconnect != "" && !h.Home.Auto && h.matchNetwork(networks()) == reconnect {
		if e := h.startLAN(reconnect); e != nil {
			platform.Alert("未恢复原网卡，请在管理页手动开启连接。")
		}
	}
	go s.Serve(l)
	go h.expireTransfers()
	go h.watchHome()
	if !silent {
		go platform.Open(home)
	}
	platform.RunTray(h.tray())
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
			platform.Alert("重启失败，请重新打开 YaoLink.exe。")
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

func (h *hub) tray() platform.Tray {
	return platform.Tray{
		HomeURL: home,
		Quit:    h.Quit,
		Inbox: func() (string, error) {
			h.Lock()
			dir := h.Exchange.dir
			h.Unlock()
			return cleanDir(dir)
		},
		Stop: func(restart bool) error {
			h.Lock()
			defer h.Unlock()
			return h.stopLocked(restart)
		},
	}
}
