package desktop

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestDirectPlayWithoutQueue(t *testing.T) {
	for _, idle := range []bool{false, true} {
		h, lan := fixture()
		k := paired(t, h, lan)
		h.Options.Favorites = true
		id := "client/bili"
		a := &agent{Seen: time.Now(), Tabs: []state{{ID: id, Site: "哔哩哔哩", Standby: idle, LibraryCap: true}}, Queue: make(chan pending, 1)}
		h.Agents["client"] = a
		cmd := `{"Action":"openItem","ID":"client/bili","Item":"BV0000000001:1","Origin":"favorites"}`
		if r := request(lan, "cmd", cmd, k, nil); r.Code != 409 {
			t.Fatal("unlisted item", r.Code)
		}
		h.remember(h.shelf(id), pending{Owner: k, Cmd: command{Action: "favorites"}}, []byte(testRows))
		if idle {
			h.Options.Standby = false
			if r := request(lan, "cmd", cmd, k, nil); r.Code != 403 {
				t.Fatal("standby disabled", r.Code)
			}
			h.Options.Standby = true
		}
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- request(lan, "cmd", cmd, k, nil) }()
		select {
		case p := <-a.Queue:
			if p.Cmd.Action != "jump" || p.Cmd.Item != "BV0000000001:1" || p.Standby != idle {
				t.Fatal(p)
			}
			p.Reply <- answer{}
		case r := <-result:
			t.Fatalf("unexpected %d %s", r.Code, r.Body.String())
		case <-time.After(2 * time.Second):
			t.Fatal("not dispatched")
		}
		if r := <-result; r.Code != 200 {
			t.Fatal(r.Code)
		}
	}
}

func TestStopProtection(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	for _, path := range []string{"quit", "restart", "startup", "startupToggle", "unlockManager", "unlockAction", "unlockStatus", "allowSession"} {
		if request(lan, path, "{}", k, nil).Code != 404 {
			t.Fatal("admin path exposed", path)
		}
	}
	h.Streams = 1
	if h.stopLocked(true) == nil {
		t.Fatal("interrupted download")
	}
	h.Streams = 0
	h.Exchange.active = 1
	if h.stopLocked(false) == nil {
		t.Fatal("interrupted upload")
	}
	h.Exchange.active = 0
	h.PendingBlocks = map[string]time.Time{"live": time.Now().Add(time.Second), "paused": time.Now().Add(-time.Second)}
	if h.stopLocked(false) == nil || h.Stopping || len(h.PendingBlocks) != 1 {
		t.Fatal("gap between chunks")
	}
	delete(h.PendingBlocks, "live")
	if h.stopLocked(true) != nil || !h.Restart || !h.Stopping || h.stopLocked(false) == nil {
		t.Fatal("restart gate")
	}
}
