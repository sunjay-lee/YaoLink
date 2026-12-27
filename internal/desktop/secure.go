package desktop

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/grandcat/zeroconf"
	qr "github.com/skip2/go-qrcode"

	"yaolink.local/desktop/internal/platform"
)

const securePort = "39822"

type profile struct {
	IP, Adapter         string
	Auto, Web, OpenBili bool
	Key                 []byte
	Known               map[string]device
}
type pairing struct {
	Code, Pin, Request, Name string
	Image                    string
	End                      time.Time
}

func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func trustPath() string      { return filepath.Join(filepath.Dir(configPath()), "home3.dat") }
func (h *hub) loadHome() error {
	b, e := os.ReadFile(trustPath())
	if os.IsNotExist(e) {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		h.Home.Key, err = x509.MarshalECPrivateKey(k)
		if err != nil {
			return err
		}
		h.Home.Known = map[string]device{}
		h.Home.Web = false // Plain HTTP is an explicit opt-in on a fresh profile.
		return h.saveHome()
	}
	if e != nil {
		return e
	}
	b, e = platform.Protect(b, false)
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, &h.Home); e != nil || h.Home.Known == nil {
		return errors.New("配置损坏")
	}
	_, e = x509.ParseECPrivateKey(h.Home.Key)
	return e
}
func (h *hub) saveHome() error {
	if configPath() == "" {
		return errors.New("找不到用户目录")
	}
	b, e := json.Marshal(h.Home)
	if e != nil {
		return e
	}
	b, e = platform.Protect(b, true)
	if e != nil {
		return e
	}
	p := trustPath()
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	if e = os.WriteFile(p+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(p+".tmp", p)
}
func (h *hub) certificate(ip string) (*tls.Config, error) {
	k, e := x509.ParseECPrivateKey(h.Home.Key)
	if e != nil {
		return nil, e
	}
	sn, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if e != nil {
		return nil, e
	}
	now := time.Now()
	t := &x509.Certificate{SerialNumber: sn, Subject: pkix.Name{CommonName: "YaoLink local"}, NotBefore: now.Add(-24 * time.Hour), NotAfter: now.AddDate(5, 0, 0), IPAddresses: []net.IP{net.ParseIP(ip)}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
	if e != nil {
		return nil, e
	}
	spki, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	h.Pair.Pin = digest(spki)
	// TLS proves possession. Trust is decided on every request using the enrolled SPKI.
	return &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAnyClientCert, SessionTicketsDisabled: true, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: k}}}, nil
}
func (h *hub) appHandler(n *network) http.Handler {
	next := h.handler(n)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		peer, _, _ := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(peer)
		if r.TLS == nil || len(r.TLS.PeerCertificates) < 1 || !ip.IsPrivate() || !n.subnet.Contains(ip) || r.Host != n.IP+":"+securePort || r.Header.Get("X-Yao") != "1" || r.Header.Get("Origin") != "" {
			bad(w, 403, "仅限本地 App")
			return
		}
		id := digest(r.TLS.PeerCertificates[0].RawSubjectPublicKeyInfo)
		path := r.URL.Path
		if path == "/enroll" && r.Method == "POST" {
			var x struct{ Code, Name string }
			if !decode(w, r, &x) {
				return
			}
			h.Lock()
			defer h.Unlock()
			if h.Current.IP != n.IP || len(x.Code) != 48 || x.Code != h.Pair.Code || time.Now().After(h.Pair.End) {
				bad(w, 403, "二维码无效或已使用，请重新生成")
				return
			}
			h.Pair.Code, h.Pair.Image = "", ""
			h.Pair.Request = id
			h.Pair.Name = safeName(strings.TrimSpace(x.Name))
			h.Pair.End = time.Now().Add(120 * time.Second)
			out(w, true)
			return
		}
		if path == "/power/display" {
			h.displayRequest(w, r, id)
			return
		}
		if strings.HasPrefix(path, "/power/") {
			h.powerRequest(w, r, id)
			return
		}
		if !(path == "/cmd" || path == "/leave" || path == "/state" || strings.HasPrefix(path, "/fetch/") || strings.HasPrefix(path, "/link/")) {
			bad(w, 404, "无此服务")
			return
		}
		h.Lock()
		if h.Current.IP != n.IP {
			h.Unlock()
			bad(w, 403, "连接已停止")
			return
		}
		d, ok := h.Home.Known[id]
		if !ok {
			wait := h.Pair.Request == id && time.Now().Before(h.Pair.End)
			h.Unlock()
			if wait {
				bad(w, 425, "请在电脑端确认配对")
			} else {
				bad(w, 401, "设备未授权或已移除")
			}
			return
		}
		k, live := h.byID(d.ID)
		if k == "" {
			k = token()
			live = d
		}
		live.IP = peer
		h.Devices[k] = live
		h.Unlock()
		r.Host = n.IP + ":" + port
		r.Header.Set("Origin", "http://"+r.Host)
		r.Header.Set("Authorization", "Bearer "+k)
		next.ServeHTTP(w, r)
	})
}
func (h *hub) forget(id string) error {
	for sig, d := range h.Home.Known {
		if d.ID == id {
			delete(h.Home.Known, sig)
			if e := h.saveHome(); e != nil {
				h.Home.Known[sig] = d
				return e
			}
		}
	}
	if id == h.Power.Owner {
		h.cancelPowerLocked("手机已移除，电源请求已取消")
	}
	if k, _ := h.byID(id); k != "" {
		h.revoke(k)
	}
	return nil
}
func (h *hub) rememberGrant(d device) error {
	if !d.App {
		return nil
	}
	for sig, was := range h.Home.Known {
		if d.ID == was.ID {
			h.Home.Known[sig] = d
			if e := h.saveHome(); e != nil {
				h.Home.Known[sig] = was
				return e
			}
			return nil
		}
	}
	return errors.New("设备已移除")
}
func (h *hub) trustStatus(info map[string]any) {
	info["auto"] = h.Home.Auto
	info["launch"] = h.Home.OpenBili
	info["webActive"] = h.Browser != nil
	info["savedIP"] = h.Home.IP
	info["web"] = h.Home.Web
	info["notice"] = h.NetNote
	info["canAuto"] = h.Home.Adapter != ""
	known := []device{}
	for _, d := range h.Home.Known {
		if k, _ := h.byID(d.ID); k == "" {
			known = append(known, d)
		}
	}
	info["offline"] = known
	if h.Current.IP == "" || time.Now().After(h.Pair.End) {
		h.Pair.Image = ""
		return
	}
	info["appTTL"] = int(time.Until(h.Pair.End).Seconds())
	if h.Pair.Request != "" {
		info["pending"] = h.Pair.Name
		info["verify"] = h.Pair.Request[:8]
		return
	}
	if h.Pair.Code != "" {
		if h.Pair.Image == "" {
			s := "yaolink3|" + h.Current.IP + "|" + h.Pair.Pin + "|" + h.Pair.Code
			img, _ := qr.Encode(s, qr.Medium, -8)
			h.Pair.Image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(img)
		}
		info["appQR"] = h.Pair.Image
	}
}
func (h *hub) watchHome() {
	for {
		time.Sleep(6 * time.Second)
		h.Lock()
		if h.Stopping {
			h.Unlock()
			return
		}
		if h.Home.Auto {
			ip := h.matchNetwork(networks())
			if h.Current.IP != "" && h.Current.IP != ip {
				h.rebindLAN("", true)
			}
			if ip == "" {
				h.NetNote = "等待已信任的家庭网卡和网关，或手动选择新网卡"
			} else if h.LAN == nil {
				if ip != h.Home.IP {
					h.Home.IP = ip
					if h.saveHome() != nil {
						h.NetNote = "网卡配置无法写入"
					}
				}
				if e := h.rebindLAN(ip, true); e != nil {
					h.NetNote = e.Error()
				} else if h.AtLogin && h.Home.OpenBili {
					h.AtLogin = false
					_, online := h.tabs()
					if !online {
						go platform.Open("https://www.bilibili.com/")
					}
				}
			}
		}
		h.Unlock()
	}
}

// Only public, non-authoritative hints are advertised. The phone must check the full pin.
func (h *hub) announce(n network) {
	nic, e := net.InterfaceByName(n.Name)
	if e != nil {
		return
	}
	name := "YaoLink-" + h.Pair.Pin[:12]
	srv, e := zeroconf.RegisterProxy(name, "_yaolink._tcp", "local.", 39822, name, []string{n.IP}, []string{"v=3"}, []net.Interface{*nic})
	if e == nil {
		h.Advert = srv
	} else {
		h.NetNote = "局域网发现不可用，可用 IP 直连"
	}
}

func (h *hub) matchNetwork(all []network) string {
	match := ""
	for _, n := range all {
		if h.Home.Adapter == "" || platform.Adapter(n.Name, n.subnet) != h.Home.Adapter {
			continue
		}
		if n.IP == h.Home.IP {
			return n.IP
		}
		if match != "" {
			match = "ambiguous"
		} else {
			match = n.IP
		}
	}
	if match == "ambiguous" {
		return ""
	}
	return match
}
