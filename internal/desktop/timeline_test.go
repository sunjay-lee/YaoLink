package desktop

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFollowingOnly(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	id := "client/1"
	a := &agent{Version: "3.1.0", Seen: time.Now(), Tabs: []state{{ID: id, LibraryCap: true, FeedCap: true, Site: "哔哩哔哩"}}, Queue: make(chan pending, 4)}
	h.Agents["client"] = a
	call := func(action, item string) int {
		payload, _ := json.Marshal(command{ID: id, Action: action, Item: item, Value: 1})
		return request(lan, "cmd", string(payload), k, nil).Code
	}
	if call("updates", "") != 403 {
		t.Fatal("must be opt-in")
	}
	// Settings saved by the previous release may still contain the removed grant.
	cfgBefore := h.Options
	if err := json.Unmarshal([]byte(`{"Space":true,"Updates":true}`), &cfgBefore); err != nil {
		t.Fatal(err)
	}
	h.apply(cfgBefore)
	encoded, err := json.Marshal(h.Options)
	var flags map[string]any
	if err != nil || json.Unmarshal(encoded, &flags) != nil || flags["Space"] != nil || flags["Updates"] != true {
		t.Fatal("old grant leaked or updates lost")
	}
	if call("space", "42") != 400 || call("updates", "42") != 400 || len(a.Queue) != 0 {
		t.Fatal("retired source or arbitrary UID accepted")
	}
	a.Version = "3.0.0"
	if call("updates", "") != 409 {
		t.Fatal("missing extension update")
	}
	a.Version = "3.1.0"
	act, arg := "updates", ""
	result := make(chan int, 1)
	go func() { result <- call(act, arg) }()
	select {
	case p := <-a.Queue:
		if p.Cmd.Action != act || p.Cmd.Item != arg {
			t.Fatal(p.Cmd)
		}
		h.Lock()
		msg := h.result("client", p, "", json.RawMessage(testRows))
		h.Unlock()
		p.Reply <- msg
	case <-time.After(time.Second):
		t.Fatal("no extension request")
	}
	if <-result != 200 {
		t.Fatal("failed read")
	}
	cmd := command{ID: id, Action: "enqueue", Origin: act, Item: "BV0000000001:1"}
	w := httptest.NewRecorder()
	h.localCommand(w, &cmd, k, h.shelf(id), a.Tabs[0])
	if w.Code != 200 || len(h.shelf(id).Items) != 1 {
		t.Fatal("cannot queue result", w.Body)
	}
	cfg := h.Options
	cfg.Updates = false
	h.apply(cfg)
	if len(h.shelf(id).Items)+len(h.shelf(id).Known) > 0 {
		t.Fatal("grant revoked")
	}
}
