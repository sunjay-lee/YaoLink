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
	if call(owner, "openItem", "BV0000000003:1") != 409 || call("other", "openItem", a) != 409 {
		t.Fatal("outside catalog")
	}
	if call(owner, "openItem", a) != 200 || call(owner, "openItem", b) != 200 {
		t.Fatal("catalog playback")
	}
	f.Favorites = false
	h.apply(f)
	if len(s.Known) > 0 || h.result("browser", p, "", json.RawMessage(testRows)).Error == "" {
		t.Fatal("disabled source still available")
	}
}
