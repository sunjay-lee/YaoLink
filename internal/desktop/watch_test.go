package desktop

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAccountQueue(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	const A, B, C, D = "BV0000000001:1", "BV0000000002:1", "BV0000000003:1", "BV0000000004:1"
	const id = "client/1"
	st := state{ID: id, Site: "哔哩哔哩", LibraryCap: true, FeedCap: true, Ready: true, Media: D}
	a := &agent{Tabs: []state{st}, Queue: make(chan pending, 5), Seen: time.Now(), Version: "3.1.1"}
	h.Agents["client"] = a
	s := h.shelf(id)
	s.Items = []videoItem{{Key: D, Title: "Temporary", Origin: "popular", owner: k}}
	rows := []videoItem{{Key: A, Title: "A"}, {Key: B, Title: "B"}, {Key: C, Title: "C"}}
	snapshot, _ := json.Marshal(map[string]any{"rows": rows})
	cmd := func(action, item, origin string) command {
		return command{Action: action, ID: id, Item: item, Origin: origin, Value: 1}
	}
	send := func(c command) *httptest.ResponseRecorder {
		data, _ := json.Marshal(c)
		return request(lan, "cmd", string(data), k, nil)
	}
	forward := func(c command, want string) {
		t.Helper()
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- send(c) }()
		select {
		case w := <-result:
			t.Fatalf("%v expected a browser request %d %s", c, w.Code, w.Body)
		case p := <-a.Queue:
			h.Lock()
			payload := snapshot
			if want != "" {
				if p.Cmd.Action != "jump" || p.Cmd.Item != want {
					t.Fatalf("bad jump %v want %s", p.Cmd, want)
				}
				payload, _ = json.Marshal(map[string]string{"opened": want})
				st.Media = want
				a.Tabs[0] = st
			}
			rsp := h.result("client", p, "", payload)
			h.pump(a, st)
			h.Unlock()
			p.Reply <- rsp
			if w := <-result; w.Code != 200 {
				t.Fatal(w.Body)
			}
		case <-time.After(time.Second):
			t.Fatal("hung")
		}
	}
	if w := send(cmd("addLater", D, "queue")); w.Code != 403 {
		t.Fatal("must opt in")
	}
	h.Options.LaterWrite = true
	if w := send(cmd("addLater", A, "ranking")); w.Code != 409 {
		t.Fatal("must verify origin")
	}
	forward(cmd("watchQueue", "", ""), "")
	if s.Watch == nil || s.Watch.Started || len(s.Items) != 1 {
		t.Fatal("opening must not autoplay or delete local content")
	}
	if s.accountPlaying() {
		t.Fatal("browsing must not start playback")
	}
	forward(cmd("playWatch", B, "watchQueue"), B)
	forward(cmd("next", "", ""), C)
	if w := send(cmd("next", "", "")); w.Code != 409 || !strings.Contains(w.Body.String(), "末尾") {
		t.Fatal(w.Body)
	}
	forward(cmd("prev", "", ""), B)
	s.Known[k+"/popular/"+D] = s.Items[0]
	if w := send(cmd("insert", D, "popular")); w.Code != 200 {
		t.Fatal(w.Body)
	}
	forward(cmd("next", "", ""), D)
	st.EndID, st.EndMedia = "test1", D
	h.pump(a, st)
	select {
	case p := <-a.Queue:
		if p.Cmd.Item != C || !p.Cmd.Move.Watch {
			t.Fatal("failed to return after temporary video", p.Cmd)
		}
		body, _ := json.Marshal(map[string]string{"opened": C})
		if r := h.result("client", p, "", body); r.Error != "" {
			t.Fatal(r.Error)
		}
		st.Media = C
		h.pump(a, st)
	default:
		t.Fatal("no automatic playback")
	}
	if s.Watch.Rows[0].Key != A || len(s.Watch.Rows) != 3 || len(s.Items) != 1 {
		t.Fatal("account order or temp queue changed")
	}
	if w := send(cmd("enqueue", B, "watchQueue")); w.Code != 200 || len(s.Items) != 2 {
		t.Fatal("copy to local", w.Body)
	}
	if w := send(cmd("useTemp", "", "")); w.Code != 200 || s.Watch != nil || len(s.Items) != 2 {
		t.Fatal("must restore temporary queue", w.Body)
	}
	if w := send(cmd("playWatch", A, "watchQueue")); w.Code != 409 {
		t.Fatal("stale account play after switch")
	}
	if w := send(cmd("addLater", C, "queue")); w.Code != 409 {
		t.Fatal("cannot add unknown entry")
	}
	p := pending{Owner: k, Cmd: command{Action: "addLater", Item: B, ID: "1"}, Origin: "later", Feature: "addLater"}
	if r := h.result("client", p, "", snapshot); r.Error == "" {
		t.Fatal("must check verified flag")
	}
	verified, _ := json.Marshal(map[string]any{"rows": rows, "verified": true})
	if r := h.result("client", p, "", verified); r.Error != "" || s.accountPlaying() || s.Watch == nil || len(s.Watch.Rows) != len(rows) || len(s.Items) != 2 {
		t.Fatal("adding must not switch playback")
	}
	h.Options.LaterWrite = false
	if r := h.result("client", p, "", verified); r.Error == "" {
		t.Fatal("revoked grant")
	}
	forward(cmd("watchQueue", "", ""), "")
	f := h.Options
	f.Later = false
	h.apply(f)
	if s.Watch != nil || len(s.Items) != 1 || s.Items[0].Key != D {
		t.Fatal("revoked account items retained")
	}
}
func TestStartTemporaryFromMiddle(t *testing.T) {
	var s shelf
	const a, b, c = "BV0000000001:1", "BV0000000002:1", "BV0000000003:1"
	s.Items = []videoItem{{Key: a}, {Key: b}, {Key: c}}
	s.finishMove(&queueMove{To: s.Items[1]})
	before, back := s.previousItem()
	after, forward := s.nextItem(b)
	if len(s.Items) != 3 || !back || before.Key != a || !forward || after.Key != c {
		t.Fatal("incorrect ordering after explicit middle selection")
	}
}

func TestLaterFromMineUsesCompleteAccountOrder(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	h.Options.LaterWrite = false
	h.Options.Auto = false
	rows := make([]videoItem, 43)
	for i := range rows {
		rows[i] = probeRow(i+1, k)
	}
	st := probeMedia(rows[0].Key)
	s := h.shelf(st.ID)
	// A shared video must follow the explicitly selected list, not the first key match.
	s.Items = []videoItem{rows[0], rows[20], rows[3]}
	s.Now = rows[0]
	raw, _ := json.Marshal(map[string]any{"rows": rows})
	c := command{ID: "1", Action: "later", Value: 2}
	w := httptest.NewRecorder()
	done, feature, origin := h.localCommand(w, &c, k, s, st)
	if done || c.Action != "watchQueue" {
		t.Fatalf("Mine used a page-only read: %+v", c)
	}
	result := h.result("client", pending{Owner: k, Cmd: c, Feature: feature, Origin: origin}, "", raw)
	var page struct {
		Rows  []videoItem
		More  bool
		Total int
	}
	if result.Error != "" || json.Unmarshal(result.Data, &page) != nil || len(page.Rows) != 20 || !page.More || page.Total != 43 || page.Rows[0].Key != rows[20].Key {
		t.Fatalf("bad page 2: %s %s", result.Error, result.Data)
	}
	if s.accountPlaying() || s.Now.Key != st.Media {
		t.Fatal("browsing changed playback")
	}
	for _, action := range []string{"playWatch", "openItem"} {
		c = command{ID: "1", Action: action, Origin: "later", Item: rows[20].Key}
		done, feature, origin = h.localCommand(w, &c, k, s, st)
		if done || c.Action != "jump" || c.Move == nil || !c.Move.Watch {
			t.Fatalf("%s failed to use account: %+v", action, c)
		}
		b, _ := json.Marshal(map[string]string{"opened": c.Item})
		if r := h.result("client", pending{Owner: k, Cmd: c, Feature: feature, Origin: origin}, "", b); r.Error != "" {
			t.Fatal(r.Error)
		}
		st.Media = c.Item
		h.pump(&agent{}, st)
		if !s.accountPlaying() || len(s.Items) != 3 {
			t.Fatal("wrong queue mode or lost temporary rows")
		}
		for act, want := range map[string]string{"prev": rows[19].Key, "next": rows[21].Key} {
			cmd := command{Action: act, ID: "1"}
			if ok, why := s.step(st, k, &cmd, h.Options); !ok || cmd.Item != want || !cmd.Move.Watch {
				t.Errorf("%s: %s got %s", act, why, cmd.Item)
			}
			s.InFlight = nil
		}
	}
	// Replacing the snapshot may invalidate an old Mine row. Never fall back to the temporary duplicate.
	s.Watch.replace(rows[:20])
	w = httptest.NewRecorder()
	h.localCommand(w, &command{Action: "openItem", Origin: "later", Item: rows[20].Key}, k, s, st)
	if w.Code != 409 {
		t.Fatal("stale entry used a different source")
	}
	h.Options.Queue = false
	c = command{ID: "1", Action: "later", Value: 2}
	if done, _, _ := h.localCommand(httptest.NewRecorder(), &c, k, s, st); done || c.Action != "later" {
		t.Fatal("standalone browsing must remain available when queue is off")
	}
}
