package desktop

import (
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
)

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
	return h.rebindLAN(ip, false)
}

// Only automatic network recovery can carry over a confirmed PC timer.
// Explicitly stopping or changing the listener still cancels power requests.
func (h *hub) rebindLAN(ip string, automatic bool) error {
	var n network
	for _, x := range networks() {
		if x.IP == ip {
			n = x
		}
	}
	if ip != "" && n.IP == "" {
		return errors.New("没有找到该网卡，请刷新页面")
	}
	if !automatic || h.Power.Phase != "waiting" || !h.Power.Scheduled {
		h.cancelPowerLocked("连接变更，电源请求已取消")
	}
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
