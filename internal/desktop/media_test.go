package desktop

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

const testRows = `{"rows":[{"key":"BV0000000001:1","image":"https://i0.hdslb.com/bfs/demo.jpg","title":"甲"},{"key":"BV0000000002:2","title":"乙"}]}`

func TestMediaSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	h, lan := fixture()
	owner := paired(t, h, lan)
	for _, k := range []string{"folders", "favorites", "later"} {
		if h.Options.allowed(k) || request(lan, "cmd", `{"Action":"`+k+`"}`, owner, nil).Code != 403 {
			t.Fatal("personal data enabled by default", k)
		}
	}
	if request(lan, "features", `{"Features":{"Favorites":true}}`, owner, nil).Code != 404 {
		t.Fatal("remote settings")
	}
	f := defaults()
	f.Favorites = true
	f.Covers = false
	if err := h.saveOptions(f); err != nil {
		t.Fatal(err)
	}
	fresh := newHub()
	fresh.loadOptions()
	if fresh.Options != f {
		t.Fatal("preference persistence")
	}
	p := pending{Owner: owner, Cmd: command{ID: "1", Action: "favorites"}}
	r := h.result("browser", p, "", json.RawMessage(testRows))
	if r.Error != "" || strings.Contains(string(r.Data), "hdslb.com") {
		t.Fatal(r)
	}
	s := h.shelf("browser/1")
	call := func(who, act, key string) int {
		w := httptest.NewRecorder()
		h.localCommand(w, &command{Action: act, Item: key, Origin: "favorites"}, who, s, state{})
		if strings.Contains(w.Body.String(), "hdslb.com") {
			t.Fatal("thumbnail visible")
		}
		return w.Code
	}
	const a, b = "BV0000000001:1", "BV0000000002:2"
	if call(owner, "openItem", "BV0000000003:1") != 409 || call("other", "enqueue", a) != 409 {
		t.Fatal("outside catalog")
	}
	if call(owner, "enqueue", a) != 200 || call(owner, "enqueue", b) != 200 || call(owner, "insert", b) != 200 || len(s.Items) != 2 || s.Items[0].Key != b {
		t.Fatal("queue order")
	}
	if call(owner, "moveUp", a) != 200 || s.Items[0].Key != a {
		t.Fatal("move")
	}
	f.Favorites = false
	h.apply(f)
	if len(s.Items)+len(s.Known) > 0 || h.result("browser", p, "", json.RawMessage(testRows)).Error == "" {
		t.Fatal("disabled source still available")
	}
}
func TestEndAndRestore(t *testing.T) {
	h, lan := fixture()
	owner := paired(t, h, lan)
	a := &agent{Queue: make(chan pending, 8)}
	st := state{ID: "client/2", Media: "BV0000000001:1", LibraryCap: true, EndMedia: "BV0000000001:1", EndFull: true, EndID: "end-1"}
	s := h.shelf(st.ID)
	const next = "BV0000000002:1"
	s.Items = []videoItem{{Key: next, Origin: "playlist", owner: owner}}
	expect := func(action string) pending {
		t.Helper()
		if len(a.Queue) != 1 {
			t.Fatalf("want one %s, got %d", action, len(a.Queue))
		}
		p := <-a.Queue
		if p.Cmd.Action != action || p.Cmd.ID != "2" {
			t.Fatal(p.Cmd)
		}
		return p
	}
	h.pump(a, st)
	h.pump(a, st)
	p := expect("jump")
	if p.Cmd.Item != next || p.Cmd.Value != 1 || p.Cmd.Source != st.Media {
		t.Fatal(p.Cmd)
	}
	if h.result("client", p, "", json.RawMessage(`{"opened":"BV0000000003:1"}`)).Error == "" || len(s.Items) != 1 {
		t.Fatal("bad acknowledgement")
	}
	// A rejected acknowledgement cannot later be replayed as a success.
	if h.result("client", p, "", json.RawMessage(`{"opened":"BV0000000002:1"}`)).Error == "" {
		t.Fatal("replayed acknowledgement")
	}
	st.EndID = "end-retry"
	h.pump(a, st)
	p = expect("jump")
	if h.result("client", p, "", json.RawMessage(`{"opened":"BV0000000002:1","full":false}`)).Error != "" || len(s.Items) != 1 {
		t.Fatal("must retain item until ready")
	}
	st.Media = next
	st.Paused = true
	h.pump(a, st)
	if len(a.Queue) != 0 {
		t.Fatal("premature")
	}
	st.Ready = true
	h.pump(a, st)
	if len(s.Items) != 1 || s.Now.Key != next || s.Items[0].Played != 0 {
		t.Fatal("paused row must be retained without a played marker")
	}
	if expect("play").Cmd.Source != next {
		t.Fatal("target")
	}
	st.Paused = false
	h.pump(a, st)
	p = expect("fullscreen")
	if p.Cmd.Source != next || p.Cmd.Value != 1 || !h.permitted(p) {
		t.Fatal("restore")
	}
	h.Options.Restore = false
	if h.permitted(p) {
		t.Fatal("restore still permitted")
	}
	s.Items = []videoItem{{Key: next, Origin: "playlist", owner: owner}}
	h.Options.Auto = false
	st.EndID = "end-2"
	st.EndMedia = st.Media
	h.pump(a, st)
	if len(a.Queue) != 0 {
		t.Fatal("autoplay disabled")
	}
	h.revoke(owner)
	if len(s.Items) > 0 {
		t.Fatal("revoked queue")
	}
}
