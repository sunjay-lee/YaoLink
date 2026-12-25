package desktop

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Exercise the real phone endpoint, including the pending-command handoff.
// The simulated extension only acknowledges jumps to the expected key.
func TestControllerSteps(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Auto = false
	const A, B, C = "BV0000000001:1", "BV0000000002:1", "BV0000000003:1"
	st := state{ID: "client/1", Site: "哔哩哔哩", Media: A, Ready: true, Full: true, LibraryCap: true}
	a := &agent{Seen: time.Now(), Tabs: []state{st}, Queue: make(chan pending, 8)}
	h.Agents["client"] = a
	s := h.shelf(st.ID)
	s.Items = []videoItem{{Key: B, Origin: "ranking", owner: k}, {Key: C, Origin: "ranking", owner: k}}
	call := func(act string) *httptest.ResponseRecorder {
		return request(lan, "cmd", fmt.Sprintf(`{"ID":"client/1","Action":"%s"}`, act), k, nil)
	}
	drive := func(act, to string, fail bool) {
		t.Helper()
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- call(act) }()
		select {
		case w := <-done:
			t.Fatalf("%s no browser request: %d %s", act, w.Code, w.Body)
		case p := <-a.Queue:
			if to == "" {
				if p.Cmd.Action != act || p.Cmd.Move != nil {
					t.Fatal("must use player", p.Cmd)
				}
			} else {
				if p.Cmd.Action != "jump" || p.Cmd.Item != to || p.Cmd.Source != a.Tabs[0].Media || p.Cmd.Value != 1 {
					t.Fatal(p.Cmd)
				}
				if got := call(act); got.Code != 409 {
					t.Fatalf("double tap %d", got.Code)
				}
			}
			h.Lock()
			reply := json.RawMessage(fmt.Sprintf(`{"opened":"%s","full":true}`, to))
			if fail {
				reply = json.RawMessage(`{"opened":"wrong"}`)
			}
			ack := h.result("client", p, "", reply)
			if to != "" && !fail {
				a.Tabs[0].Media = to
				h.pump(a, a.Tabs[0])
			}
			h.Unlock()
			p.Reply <- ack
			w := <-done
			if (fail && w.Code != 409) || (!fail && w.Code != 200) {
				t.Fatalf("%s %d %s", act, w.Code, w.Body)
			}
		case <-time.After(time.Second):
			t.Fatal("no queued command")
		}
	}
	if w := call("prev"); w.Code != 409 || !strings.Contains(w.Body.String(), "开头") {
		t.Fatal("unrelated episode selected", w.Body)
	}
	drive("next", B, true)
	if len(s.Items) != 2 || len(s.Previous) != 0 || s.busy() {
		t.Fatal("invalid reply consumed item")
	}
	drive("next", B, false)
	drive("next", C, false)
	if w := call("next"); w.Code != 409 || !strings.Contains(w.Body.String(), "末尾") {
		t.Fatal(w.Body)
	}
	drive("prev", B, false)
	drive("next", C, false)
	drive("prev", B, false)
	drive("prev", A, false)
	if w := call("prev"); w.Code != 409 || !strings.Contains(w.Body.String(), "开头") {
		t.Fatal(w.Body)
	}
	if len(s.Items) != 2 || s.Items[0].Key != B || s.Items[1].Key != C {
		t.Fatal(s.Items)
	}
	if w := call("clear"); w.Code != 200 || s.Now.Key != "" || len(s.Items) != 0 {
		t.Fatal(w.Body)
	}
	drive("next", "", false)
	drive("prev", "", false)
}
func TestQueueRevocationAndReset(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	st := state{ID: "client/1", Site: "哔哩哔哩", Media: "BV0000000001:1", Ready: true, LibraryCap: true}
	s := h.shelf(st.ID)
	target := videoItem{Key: "BV0000000002:1", Origin: "ranking", owner: k}
	s.Items = []videoItem{target}
	c := command{ID: "1", Action: "next"}
	if ok, why := s.step(st, k, &c, h.Options); !ok {
		t.Fatal(why)
	}
	p := pending{Owner: k, Cmd: c, Origin: "ranking", Feature: "queue"}
	f := h.Options
	f.Ranking = false
	h.apply(f)
	if len(s.Items) > 0 || s.InFlight != nil || h.permitted(p) {
		t.Fatal("stale grant")
	}
	if h.result("client", p, "", json.RawMessage(`{"opened":"BV0000000002:1"}`)).Error == "" {
		t.Fatal("ack after revocation")
	}
	s.Previous = []videoItem{{Key: st.Media, Origin: "queue", owner: k}}
	s.Now = target
	h.pump(&agent{}, st)
	if s.Now.Key != "" || len(s.Previous) != 0 {
		t.Fatal("manual PC navigation should restore native controls")
	}
}
