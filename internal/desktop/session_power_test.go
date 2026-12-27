package desktop

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// All system verbs are replaced before any request. Exercise the real local,
// browser and App routers with synthetic TLS state, without opening a socket.
type sessionFixture struct {
	h               *hub
	local, web, app http.Handler
	invoked         chan string
}

func newSessionFixture(t *testing.T) *sessionFixture {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("AppData", root)
	h, web := fixture()
	if err := h.loadHome(); err != nil {
		t.Fatal(err)
	}
	var old device
	if err := json.Unmarshal([]byte(`{"ID":"phone","App":true,"Power":true}`), &old); err != nil {
		t.Fatal(err)
	}
	h.Home.Known[digest([]byte("phone"))] = old
	h.Home.Known[digest([]byte("other"))] = device{App: true, ID: "other", Power: true, Session: true}
	calls := make(chan string, 16)
	h.LockPC = func() error { calls <- "lock"; return nil }
	h.SleepPC = func() error { calls <- "sleep"; return nil }
	h.ShutdownPC = func() error { calls <- "shutdown"; return nil }
	h.Countdown = func(*hub, string) {}
	n := h.Current
	return &sessionFixture{h, h.handler(nil), web, h.appHandler(&n), calls}
}

func (f *sessionFixture) serve(peer, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "https://192.168.1.25:"+securePort+"/"+path, strings.NewReader(body))
	r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{{RawSubjectPublicKeyInfo: []byte(peer)}}}
	r.RemoteAddr = "192.168.1.61:5555"
	r.Header.Set("X-Yao", "1")
	w := httptest.NewRecorder()
	f.app.ServeHTTP(w, r)
	return w
}

func (f *sessionFixture) call(t *testing.T, peer, path, body string, expected int) map[string]any {
	t.Helper()
	w := f.serve(peer, path, body)
	if w.Code != expected {
		t.Fatalf("%s: want %d, got %d %s", path, expected, w.Code, w.Body.String())
	}
	if expected != 200 {
		return nil
	}
	var data map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func (f *sessionFixture) grant(t *testing.T, route string, enabled bool) {
	t.Helper()
	r := httptest.NewRequest("POST", "http://"+control+"/"+route, strings.NewReader(fmt.Sprintf(`{"ID":"phone","Enabled":%t}`, enabled)))
	r.RemoteAddr = "127.0.0.1:3000"
	r.Header.Set("Origin", "http://"+control)
	r.Header.Set("X-Yao", "1")
	w := httptest.NewRecorder()
	f.local.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("%s: %d %s", route, w.Code, w.Body.String())
	}
}

func (f *sessionFixture) prepare(t *testing.T, action string) string {
	t.Helper()
	j := f.call(t, "phone", "power/prepare", fmt.Sprintf(`{"Action":%q,"Delay":0}`, action), 200)
	id, _ := j["id"].(string)
	if b, err := hex.DecodeString(id); err != nil || len(b) != 24 || j["action"] != action || j["phase"] != "prepared" ||
		j["canSession"] != true || j["host"] == "" || j["delay"] != float64(0) {
		t.Fatalf("malformed prepare response: %v", j)
	}
	return fmt.Sprintf(`{"Action":%q,"Delay":0,"ID":%q}`, action, id)
}

func TestSessionPowerGrants(t *testing.T) {
	f := newSessionFixture(t)
	before := f.call(t, "phone", "state", "{}", 200)["shutdown"].(map[string]any)
	if before["canSession"] != false || before["canShutdown"] != true {
		t.Fatal("legacy permissions broadened")
	}
	key := paired(t, f.h, f.web)
	for _, path := range []string{"allowSession", "power/prepare", "power/confirm", "power/cancel", "power/beat"} {
		if got := request(f.web, path, `{"Action":"sleep","Delay":0,"ID":"phone","Enabled":true}`, key, nil); got.Code != 404 {
			t.Fatal(path, got.Code)
		}
	}
	f.call(t, "phone", "allowSession", `{"ID":"phone","Enabled":true}`, 404)
	f.call(t, "untrusted", "power/prepare", `{"Action":"lock","Delay":0}`, 403)
	f.call(t, "phone", "power/prepare", `{"Action":"sleep","Delay":0}`, 403)
	f.call(t, "phone", "power/prepare", `{"Action":"lock","Delay":0}`, 403)
	f.grant(t, "allowShutdown", false)
	if f.call(t, "phone", "state", "{}", 200)["shutdown"] != nil {
		t.Fatal("ungated power controls")
	}
	f.grant(t, "allowSession", true)
	status := f.call(t, "phone", "state", "{}", 200)["shutdown"].(map[string]any)
	if status["canShutdown"] != false || status["canSession"] != true {
		t.Fatal(status)
	}
	f.call(t, "phone", "power/prepare", `{"Delay":0}`, 403)
	f.call(t, "phone", "power/prepare", `{"Action":"shutdown","Delay":0}`, 403)
	reloaded := newHub()
	if e := reloaded.loadHome(); e != nil {
		t.Fatal(e)
	}
	d := reloaded.Home.Known[digest([]byte("phone"))]
	if !d.Session || d.Power {
		t.Fatal("independent grant not persisted")
	}
	body := f.prepare(t, "sleep")
	f.grant(t, "allowShutdown", true)
	f.grant(t, "allowShutdown", false)
	if f.h.Power.Phase != "prepared" {
		t.Fatal("unrelated revocation cancelled job")
	}
	f.grant(t, "allowSession", false)
	f.call(t, "phone", "power/confirm", body, 403)
	f.grant(t, "allowSession", true)
	f.call(t, "phone", "power/confirm", body, 409)
	if f.h.Power.Phase != "cancelled" || len(f.invoked) != 0 {
		t.Fatal("stale grant used")
	}
}

func TestSessionPowerBinding(t *testing.T) {
	f := newSessionFixture(t)
	f.grant(t, "allowSession", true)
	for _, invalid := range []string{
		`{"Action":"lock","Delay":30}`, `{"Action":"sleep","Delay":30}`,
		`{"Action":null,"Delay":0}`, `{"Action":"","Delay":0}`, `{"Action":"restart","Delay":0}`,
		`{"Acton":"sleep","Delay":0}`, `{"Action":"sleep"}`, `{"Action":"sleep","Delay":0}{}`,
	} {
		f.call(t, "phone", "power/prepare", invalid, 400)
	}
	body := f.prepare(t, "lock")
	f.call(t, "other", "power/prepare", `{"Action":"sleep","Delay":0}`, 409)
	f.call(t, "other", "power/confirm", body, 409)
	for _, mismatch := range []string{
		strings.Replace(body, "lock", "sleep", 1),
		strings.Replace(body, "lock", "shutdown", 1),
		strings.Replace(body, `"Action":"lock",`, "", 1),
		strings.Replace(body, `"Delay":0`, `"Delay":30`, 1),
	} {
		f.call(t, "phone", "power/confirm", mismatch, 409)
	}
	newer := f.prepare(t, "sleep")
	f.call(t, "phone", "power/confirm", body, 409)
	f.call(t, "phone", "power/cancel", newer, 200)
	f.call(t, "phone", "power/confirm", newer, 409)
	body = f.prepare(t, "lock")
	f.h.Power.Deadline = time.Now().Add(-time.Second)
	f.call(t, "phone", "power/confirm", body, 409)
	body = f.prepare(t, "sleep")
	f.h.Current.IP = "192.168.1.26"
	f.call(t, "phone", "power/confirm", body, 403)
	if len(f.invoked) != 0 {
		t.Fatal("unexpected dispatch")
	}
}

func TestSessionPowerTransfers(t *testing.T) {
	for _, kind := range []string{"active", "download", "chunks", "forgotten"} {
		t.Run(kind, func(t *testing.T) {
			f := newSessionFixture(t)
			f.grant(t, "allowSession", true)
			body := f.prepare(t, "sleep")
			switch kind {
			case "active":
				f.h.Exchange.active++
			case "download":
				f.h.Streams++
			case "chunks":
				f.h.PendingBlocks = map[string]time.Time{"x": time.Now().Add(time.Minute)}
			case "forgotten":
				if err := f.h.forget("phone"); err != nil {
					t.Fatal(err)
				}
			}
			want := 409
			if kind == "forgotten" {
				want = 403
			}
			f.call(t, "phone", "power/confirm", body, want)
			f.call(t, "phone", "power/prepare", `{"Action":"lock","Delay":0}`, want)
			if f.h.Power.Phase != "cancelled" || len(f.invoked) != 0 {
				t.Fatal("action not cancelled")
			}
		})
	}
}

func TestSessionPowerOnce(t *testing.T) {
	for _, action := range []string{"lock", "sleep", "shutdown"} {
		t.Run(action, func(t *testing.T) {
			f := newSessionFixture(t)
			f.grant(t, "allowSession", true)
			gate := make(chan struct{})
			do := func() error { f.invoked <- action; <-gate; return nil }
			switch action {
			case "lock":
				f.h.LockPC = do
			case "sleep":
				f.h.SleepPC = do
			case "shutdown":
				f.h.ShutdownPC = do
			}
			body := f.prepare(t, action)
			var workers sync.WaitGroup
			outcomes := make(chan int, 12)
			for i := 0; i < cap(outcomes); i++ {
				workers.Go(func() { outcomes <- f.serve("phone", "power/confirm", body).Code })
			}
			workers.Wait()
			close(outcomes)
			n := 0
			for code := range outcomes {
				switch code {
				case 200:
					n++
				case 409:
				default:
					t.Errorf("unexpected status %d", code)
				}
			}
			if n != 1 {
				t.Errorf("accepted %d confirms", n)
			}
			select {
			case got := <-f.invoked:
				if got != action {
					t.Errorf("wrong action: %s", got)
				}
			case <-time.After(time.Second):
				t.Error("did not dispatch")
			}
			busy := f.serve("other", "power/prepare", `{"Action":"sleep","Delay":0}`)
			close(gate)
			if busy.Code != 409 {
				t.Fatal("concurrent prepare succeeded")
			}
			f.phase(t, "accepted")
			f.call(t, "phone", "power/confirm", body, 409)
			if len(f.invoked) != 0 {
				t.Fatal("duplicated dispatch")
			}
		})
	}
}

func (f *sessionFixture) phase(t *testing.T, want string) {
	t.Helper()
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		f.h.Lock()
		got := f.h.Power.Phase
		f.h.Unlock()
		if got == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", want)
}

func TestSessionPowerFailure(t *testing.T) {
	f := newSessionFixture(t)
	f.grant(t, "allowSession", true)
	f.h.SleepPC = func() error { return errors.New("unsupported") }
	body := f.prepare(t, "sleep")
	reply := f.call(t, "phone", "power/confirm", body, 200)
	if reply["phase"] != "sending" || reply["action"] != "sleep" {
		t.Fatal(reply)
	}
	f.phase(t, "error")
	f.call(t, "phone", "power/confirm", body, 409)
	if len(f.invoked) != 0 {
		t.Fatal("unexpected fallback")
	}
}

type failedPowerAck struct{ *httptest.ResponseRecorder }

func (failedPowerAck) FlushError() error { return errors.New("connection closed") }

func TestSessionPowerDisconnect(t *testing.T) {
	for _, reason := range []string{"cancelled", "flush"} {
		t.Run(reason, func(t *testing.T) {
			f := newSessionFixture(t)
			f.grant(t, "allowSession", true)
			body := f.prepare(t, "sleep")
			r := httptest.NewRequest("POST", "/power/confirm", strings.NewReader(body))
			want := "error"
			if reason == "cancelled" {
				ctx, cancel := context.WithCancel(r.Context())
				cancel()
				r = r.WithContext(ctx)
				want = "cancelled"
			}
			f.h.powerRequest(failedPowerAck{httptest.NewRecorder()}, r, digest([]byte("phone")))
			if f.h.Power.Phase != want || len(f.invoked) != 0 {
				t.Fatal("failed connection could dispatch")
			}
			f.call(t, "phone", "power/confirm", body, 409)
		})
	}
}
