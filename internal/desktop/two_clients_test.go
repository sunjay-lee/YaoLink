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
)

func TestTwoClientsTLS(t *testing.T) {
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
	h.Lock()
	h.Options.Later = true
	h.rotate()
	code := h.Code
	lan := h.handler(&h.Current)
	st := state{ID: "client/1", Site: "哔哩哔哩", Media: "BV0000000003:1", LibraryCap: true, Ready: true, FeedCap: true}
	a := &agent{Seen: time.Now(), Tabs: []state{st}, Queue: make(chan pending, 8), Version: "3.1.5"}
	h.Agents["client"] = a
	h.Unlock()
	web := func(path, body, key string) *httptest.ResponseRecorder {
		return request(lan, path, body, key, func(r *http.Request) {
			r.Host = ip + ":" + port
			r.Header.Set("Origin", "http://"+r.Host)
			r.RemoteAddr = "192.168.77.11:4321"
		})
	}
	resp := web("pair", `{"Code":"`+code+`"}`, "")
	var webCred map[string]string
	if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &webCred) != nil || webCred["token"] == "" {
		t.Fatal("web pairing failed")
	}
	wk := webCred["token"]
	h.Lock()
	appKey, appDev := h.byID(h.Home.Known[id].ID)
	webDev := h.Devices[wk]
	same := appDev.IP == webDev.IP && appDev.IP != "" && appDev.App && !webDev.App && appKey != wk
	h.Unlock()
	if !same {
		t.Fatal("two distinct identities on the same IP required")
	}
	t.Log("same simulated client IP, separate identities, paired")
	if web("state", "{}", appKey).Code != 401 {
		t.Fatal("cross-transport key accepted")
	}
	const snapshot = `{"rows":[{"key":"BV0000000001:1","title":"A"},{"key":"BV0000000002:1","title":"B"}]}`
	commandBody := func(action, item string) string {
		b, _ := json.Marshal(command{ID: st.ID, Action: action, Item: item, Value: 1})
		return string(b)
	}
	drive := func(fromApp bool, action, item string) {
		t.Helper()
		h.Lock()
		a.Seen = time.Now()
		h.Unlock()
		done := make(chan string, 1)
		if fromApp {
			args1 := args("cmd", commandBody(action, item))
			go func() {
				b, err := exec.Command("java", args1[1:]...).CombinedOutput()
				if err != nil {
					done <- "java error"
					return
				}
				done <- strings.SplitN(string(b), " ", 2)[0]
			}()
		} else {
			go func() {
				if web("cmd", commandBody(action, item), wk).Code == 200 {
					done <- "200"
				} else {
					done <- "http error"
				}
			}()
		}
		select {
		case result := <-done:
			t.Fatalf("ended before command %s %s", action, result)
		case p := <-a.Queue:
			if fromApp != (p.Owner == appKey) {
				t.Fatal("wrong owner")
			}
			data := json.RawMessage(snapshot)
			if item != "" {
				if p.Cmd.Action != "jump" || p.Cmd.Item != item {
					t.Fatal("wrong jump")
				}
				data, _ = json.Marshal(map[string]string{"opened": item})
				st.Media, st.NativeWatch = item, p.Cmd.NativeWatch
			}
			h.Lock()
			a.Tabs[0] = st
			response := h.result("client", p, "", data)
			h.pump(a, st)
			h.Unlock()
			p.Reply <- response
			if result := <-done; result != "200" {
				t.Fatal(action, result)
			}
		case <-time.After(9 * time.Second):
			t.Fatal("no request", action)
		}
	}
	active := func() bool { h.Lock(); defer h.Unlock(); return a.Tabs[0].NativeWatch && !h.shelf(st.ID).busy() }
	drive(true, "watchQueue", "")
	drive(true, "playWatch", "BV0000000001:1")
	if !active() {
		t.Fatal("app activation failed")
	}
	t.Log("app started account queue")
	if web("cmd", commandBody("watchView", ""), wk).Code != 200 {
		t.Fatal("cannot view")
	}
	h.Lock()
	stillOwner := h.shelf(st.ID).Watch.Owner == appKey
	h.Unlock()
	if !stillOwner {
		t.Error("view changed owner")
	}
	t.Log("web local read preserved owner")
	drive(false, "watchQueue", "")
	if !active() {
		t.Fatal("refresh stopped queue early")
	}
	if web("leave", "{}", wk).Code != 200 {
		t.Fatal("failed to leave")
	}
	if web("state", "{}", wk).Code != 401 {
		t.Fatal("web not revoked")
	}
	check("state", "{}", "200")
	t.Log("web explicitly unpaired; app access still valid; account playback active:", active())
	if !active() {
		t.Error("account playback mode lost after second client refreshed then unpaired")
	}
	h.Lock()
	st.EndID = "A-ends"
	st.EndMedia = st.Media
	h.pump(a, st)
	h.Unlock()
	if len(a.Queue) != 0 {
		t.Fatal("desktop tried to advance a native list")
	}
	h.Lock()
	st.Media = "BV0000000002:1"
	h.pump(a, st)
	a.Tabs[0] = st
	current := a.Tabs[0].Media
	h.Unlock()
	if !active() || current != st.Media {
		t.Error("lost native results after web unpaired")
	}
}
