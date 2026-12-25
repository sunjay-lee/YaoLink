package desktop

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fixture() (*hub, http.Handler) {
	_, sub, _ := net.ParseCIDR("192.168.1.0/24")
	n := network{"192.168.1.25", "Wi-Fi", sub}
	h := newHub()
	h.Current = n
	h.rotate()
	return h, h.handler(&n)
}
func request(handler http.Handler, path, body, key string, edit func(*http.Request)) *httptest.ResponseRecorder {
	host := "192.168.1.25:" + port
	r := httptest.NewRequest("POST", "http://"+host+"/"+path, strings.NewReader(body))
	r.RemoteAddr = "192.168.1.61:1234"
	r.Header.Set("X-Yao", "1")
	r.Header.Set("Origin", "http://"+host)
	r.Header.Set("Authorization", "Bearer "+key)
	if edit != nil {
		edit(r)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}
func paired(t *testing.T, h *hub, lan http.Handler) string {
	body := "{\"Code\":\"" + h.Code + "\"}"
	w := request(lan, "pair", body, "", nil)
	var r map[string]string
	if json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r["token"]) != 48 {
		t.Fatal(w.Body.String())
	}
	if request(lan, "pair", body, "", nil).Code != 401 {
		t.Fatal("code replay")
	}
	return r["token"]
}
func TestControls(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	for _, c := range []struct {
		path, body, key string
		code            int
	}{
		{"state", "{}", "", 401}, {"state", "{}", k, 200}, {"export", "{}", k, 404}, {"quit", "{}", k, 404}, {"cmd", `{"ID":"system","Action":"typing"}`, k, 400}, {"cmd", `{"ID":"fake/123","Action":"rate","Value":15}`, k, 400}, {"cmd", `{"ID":"fake/123","Action":"toggle"}`, k, 409}, {"leave", "{}", k, 200}, {"state", "{}", k, 401}} {
		if got := request(lan, c.path, c.body, c.key, nil); got.Code != c.code {
			t.Fatal(c, got.Code)
		}
	}
}
func TestBoundaries(t *testing.T) {
	h, lan := fixture()
	for _, f := range []func(*http.Request){func(r *http.Request) { r.Host = "some.site" }, func(r *http.Request) { r.RemoteAddr = "192.168.2.88:1234" }, func(r *http.Request) { r.Header.Set("Origin", "https://example.org") }, func(r *http.Request) { r.Header.Del("X-Yao") }} {
		if request(lan, "pair", "{}", "", f).Code != 403 {
			t.Fatal("origin/peer guard")
		}
	}
	if request(h.handler(nil), "status", "{}", "", nil).Code != 403 {
		t.Fatal("non-local admin")
	}
	for i := 0; i < 8; i++ {
		if request(lan, "pair", "{}", "", nil).Code != 401 {
			t.Fatal("attempt counter")
		}
	}
	if request(lan, "pair", "{}", "", nil).Code != 429 {
		t.Fatal("rate limit")
	}
	h.rotate()
	h.Expiry = time.Now().Add(-time.Minute)
	if request(lan, "pair", "{}", "", nil).Code != 429 {
		t.Fatal("expired code")
	}
}
func TestForward(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	const id = "012345678901234567890123"
	agent := &agent{Seen: time.Now(), Queue: make(chan pending, 2), Waiting: map[string]pending{}, Tabs: []state{{ID: id + "/9"}}}
	h.Agents[id] = agent
	result := make(chan int, 1)
	go func() { result <- request(lan, "cmd", `{"ID":"`+id+`/9","Action":"seek","Value":130}`, k, nil).Code }()
	bridge := func(key string) *httptest.ResponseRecorder {
		return request(h.handler(nil), "bridge", `{"Client":"`+id+`","Key":"`+key+`","Tabs":[{"ID":"9"}]}`, "", func(r *http.Request) {
			r.RemoteAddr = "127.0.0.1:3456"
			r.Host = control
			r.Header.Set("Origin", "chrome-extension://test")
		})
	}
	w := bridge("")
	var cmd struct {
		Key string
		Cmd command
	}
	if json.Unmarshal(w.Body.Bytes(), &cmd) != nil || cmd.Cmd.Value != 130 || cmd.Cmd.ID != "9" || cmd.Key == "" {
		t.Fatal(w.Body.String())
	}
	bridge(cmd.Key)
	if <-result != 200 {
		t.Fatal("no ack")
	}
}

func TestActivationGuard(t *testing.T) {
	h, _ := fixture()
	const client = "012345678901234567890123"
	p := pending{Cmd: command{ID: "8", Action: "fullscreen", Value: 1}, Until: time.Now().Add(time.Second), Owner: "phone"}
	a := &agent{Waiting: map[string]pending{"once": p}}
	h.Agents[client] = a
	if h.consumeActivation(client, "once") {
		t.Fatal("revoked device")
	}
	h.Devices["phone"] = device{}
	if h.consumeActivation("other", "once") || h.consumeActivation(client, "wrong") {
		t.Fatal("wrong sender")
	}
	if !h.consumeActivation(client, "once") || h.consumeActivation(client, "once") {
		t.Fatal("activation must be single use")
	}
	p.Cmd.Value = 0
	a.Waiting["exit"] = p
	if h.consumeActivation(client, "exit") {
		t.Fatal("exit requires no input")
	}
	p.Cmd.Value = 1
	p.Cmd.Action = "toggle"
	a.Waiting["play"] = p
	if h.consumeActivation(client, "play") {
		t.Fatal("unrelated command")
	}
	p.Cmd.Action = "fullscreen"
	p.Until = time.Now().Add(-time.Second)
	a.Waiting["old"] = p
	if h.consumeActivation(client, "old") {
		t.Fatal("expired command")
	}
}

func TestPlaylistResponseAndStalePick(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	const id = "012345678901234567890123"
	a := &agent{Seen: time.Now(), Queue: make(chan pending, 2), Waiting: map[string]pending{}, Tabs: []state{{ID: id + "/9", Site: "哔哩哔哩", ListCap: true, Media: "BV0000000000:1"}}}
	h.Agents[id] = a
	if w := request(lan, "cmd", `{"ID":"`+id+`/9","Action":"pick","Source":"BV0000000000:2","Item":"BV0000000000:3"}`, k, nil); w.Code != 409 {
		t.Fatal("stale source")
	}
	if w := request(lan, "cmd", `{"ID":"`+id+`/9","Action":"pick","Item":"X"}`, k, nil); w.Code != 400 {
		t.Fatal("missing source")
	}
	bridge := func(body string) *httptest.ResponseRecorder {
		return request(h.handler(nil), "bridge", body, "", func(r *http.Request) {
			r.RemoteAddr = "127.0.0.1:4567"
			r.Host = control
			r.Header.Set("Origin", "chrome-extension://test")
		})
	}
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() { response <- request(lan, "cmd", `{"ID":"`+id+`/9","Action":"playlist"}`, k, nil) }()
	w := bridge(`{"Client":"` + id + `","Tabs":[{"ID":"9","Site":"哔哩哔哩","ListCap":true,"Media":"BV0000000000:1"}]}`)
	var m struct {
		Key string
		Cmd command
	}
	if json.Unmarshal(w.Body.Bytes(), &m) != nil || m.Key == "" || m.Cmd.Action != "playlist" {
		t.Fatal(w.Body.String())
	}
	titles := strings.Repeat("A", 250000)
	ack := bridge(`{"Client":"` + id + `","Key":"` + m.Key + `","Data":{"parts":["` + titles + `"]}}`)
	if ack.Code != 200 {
		t.Fatal(ack.Code)
	}
	if w := <-response; w.Code != 200 || !strings.Contains(w.Body.String(), titles) {
		t.Fatal("large list truncated")
	}
}
