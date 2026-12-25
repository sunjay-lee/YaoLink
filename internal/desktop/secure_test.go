package desktop

import (
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"yaolink.local/desktop/internal/platform"
)

func TestAddressChange(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("synthetic adapter")
	}
	h, _ := fixture()
	n := h.Current
	h.Home.IP = n.IP
	h.Home.Adapter = platform.Adapter(n.Name, n.subnet)
	virtual := n
	virtual.Name = "WSL"
	if h.matchNetwork([]network{virtual}) != "" {
		t.Fatal("substituted virtual adapter")
	}
	n.IP = "192.168.1.96"
	if h.matchNetwork([]network{virtual, n}) != n.IP {
		t.Fatal("DHCP renewal")
	}
	n2 := n
	n2.IP = "192.168.1.27"
	if h.matchNetwork([]network{n2, n}) != "" {
		t.Fatal("ambiguous")
	}
}
func TestProfile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	h := newHub()
	if e := h.loadHome(); e != nil {
		t.Fatal(e)
	}
	if h.Home.Web {
		t.Fatal("new profiles must opt in to HTTP")
	}
	h.Home.Auto = true
	h.Home.Adapter = "a"
	h.Home.Web = false
	h.Home.IP = "192.168.50.10"
	h.Home.Known["test"] = device{ID: "android", App: true, Files: true}
	if e := h.saveHome(); e != nil {
		t.Fatal(e)
	}
	if _, e := h.certificate(h.Home.IP); e != nil {
		t.Fatal(e)
	}
	b := newHub()
	if e := b.loadHome(); e != nil {
		t.Fatal(e)
	}
	if _, e := b.certificate("192.168.50.88"); e != nil {
		t.Fatal(e)
	}
	if !b.Home.Auto || b.Home.Web || b.Pair.Pin != h.Pair.Pin || !b.Home.Known["test"].Files {
		t.Fatal("profile did not survive restart")
	}
	if b.forget("android") != nil || b.loadHome() != nil || len(b.Home.Known) != 0 {
		t.Fatal("revocation not saved")
	}
}
func TestMobileJavaTLS(t *testing.T) {
	if os.Getenv("YAOLINK_INTEROP") != "1" || runtime.GOOS != "linux" {
		t.Skip("optional OpenJDK test, loopback only")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	run := func(args ...string) string {
		out, e := exec.Command(args[0], args[1:]...).CombinedOutput()
		if e != nil {
			t.Fatal(e, string(out))
		}
		return string(out)
	}
	src, e := os.ReadFile("../../android/src/SecureLink.java")
	if e != nil {
		t.Fatal(e)
	}
	// In this isolated test environment substitute loopback for private addresses.
	path := filepath.Join(dir, "SecureLink.java")
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(src), "isSiteLocalAddress()", "isLoopbackAddress()")), 0600); err != nil {
		t.Fatal(err)
	}
	run("java", "-m", "jdk.compiler/com.sun.tools.javac.Main", "-d", dir, path, "../../tests/android/Probe.java", "../../tests/android/SigningProvider.java")
	p12 := filepath.Join(dir, "test.p12")
	run("keytool", "-genkeypair", "-keyalg", "EC", "-groupname", "secp256r1", "-alias", "test", "-keystore", p12, "-storepass", "test-only", "-dname", "CN=Test")
	ip := "127.0.0.2"
	var h *hub
	var s *http.Server
	var pin string
	start := func() {
		h = newHub()
		if err := h.loadHome(); err != nil {
			t.Fatal(err)
		}
		_, netw, _ := net.ParseCIDR("192.168.77.0/24")
		n := network{ip, "Test", netw}
		h.Current = n
		cfg, e := h.certificate(ip)
		if e != nil {
			t.Fatal(e)
		}
		pin = h.Pair.Pin
		h.Pair.Code = strings.Repeat("a", 48)
		h.Pair.End = time.Now().Add(2 * time.Minute)
		l, e := net.Listen("tcp4", ip+":"+securePort)
		if e != nil {
			t.Fatal(e)
		}
		handler := h.appHandler(&n)
		s = server(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.RemoteAddr = "192.168.77.11:10000"
			handler.ServeHTTP(w, r)
		}))
		go s.Serve(tls.NewListener(l, cfg))
	}
	start()
	defer func() { s.Close() }()
	args := func(route, body string) []string {
		return []string{"java", "-cp", dir, "cn.yaolink.lan.Probe", p12, ip, pin, route, body}
	}
	check := func(route, body, expected string) string {
		t.Helper()
		result := run(args(route, body)...)
		if !strings.HasPrefix(result, expected+" ") {
			t.Fatal(route, result)
		}
		t.Log(route, expected)
		return strings.Fields(result)[1]
	}
	check("state", "{}", "401")
	if jar := os.Getenv("YAOLINK_CONSCRYPT_JAR"); jar != "" {
		providerProbe := func(allowed string) (string, error) {
			probe := []string{"-DuseConscrypt=true", "-DallowDigestNone=" + allowed, "-cp", dir + string(os.PathListSeparator) + jar, "cn.yaolink.lan.Probe", p12, ip, pin, "state", "{}"}
			out, e := exec.Command("java", probe...).CombinedOutput()
			return string(out), e
		}
		if out, e := providerProbe("false"); e == nil || !strings.Contains(out, "FIXTURE_DIGEST_NONE_NOT_AUTHORIZED") {
			t.Fatal("expected Keystore policy rejection", out, e)
		}
		t.Log("Conscrypt rejected simulated legacy key policy")
		if out, e := providerProbe("true"); e != nil || !strings.Contains(out, "401 ") {
			t.Fatal("expected successful TLS handshake", out, e)
		}
		t.Log("Conscrypt accepted current key policy, HTTP required pairing")
	}
	data := `{"Name":"Android Test","Code":"` + strings.Repeat("a", 48) + `"}`
	id := check("enroll", data, "200")
	check("enroll", data, "403")
	check("state", "{}", "425")
	admin := func(route, payload string) {
		r := httptest.NewRequest("POST", "http://"+control+"/"+route, strings.NewReader(payload))
		w := httptest.NewRecorder()
		h.admin(w, r)
		if w.Code != 200 || !json.Valid(w.Body.Bytes()) {
			t.Fatal(w.Body.String())
		}
	}
	admin("approve", `{"ID":"`+id[:8]+`"}`)
	check("state", "{}", "200")
	check("link/list", "{}", "200")
	old := pin
	s.Close()
	ip = "127.0.0.3"
	start()
	if pin != old {
		t.Fatal("server identity changed")
	}
	check("state", "{}", "200")
	pin = strings.Repeat("0", 64)
	if out, e := exec.Command("java", args("state", "{}")[1:]...).CombinedOutput(); e == nil || !strings.Contains(string(out), "SSLHandshakeException") {
		t.Fatal("expected TLS identity rejection", string(out))
	}
	pin = old
	admin("remove", `{"ID":"`+h.Home.Known[id].ID+`"}`)
	check("state", "{}", "401")
}

func TestWebOptInPersists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	h := newHub()
	if err := h.loadHome(); err != nil {
		t.Fatal(err)
	}
	if h.Home.Web {
		t.Fatal("Web enabled before opt-in")
	}
	h.Home.Web = true
	if err := h.saveHome(); err != nil {
		t.Fatal(err)
	}
	again := newHub()
	if err := again.loadHome(); err != nil {
		t.Fatal(err)
	}
	if !again.Home.Web {
		t.Fatal("stored Web setting was lost")
	}
}
