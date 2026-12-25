package desktop

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

// Read back the actual response sent to both phone clients, not just the Go slice.
func TestRetainedQueuePlayback(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	a, b, c, d := probeRow(1, k), probeRow(2, k), probeRow(3, k), probeRow(4, k)
	st := probeMedia(a.Key)
	st.Full = true
	s := h.shelf(st.ID)
	s.Items = []videoItem{b, c, d}
	agent := &agent{Queue: make(chan pending, 10)}
	h.Agents["client"] = agent
	call := func(cmd command) command {
		t.Helper()
		w := httptest.NewRecorder()
		cmd.ID = "1"
		h.localCommand(w, &cmd, k, s, st)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		return cmd
	}
	check := func(want []videoItem, played ...string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.localCommand(w, &command{Action: "queue"}, k, s, st)
		var got struct {
			Rows []struct {
				Key    string
				Played uint64
			}
			Count   int
			Current string
		}
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Count != len(want) || len(got.Rows) != len(want) {
			t.Fatalf("queue lost items: %s", w.Body)
		}
		seen := map[string]bool{}
		for _, key := range played {
			seen[key] = true
		}
		for i, r := range got.Rows {
			if r.Key != want[i].Key || (r.Played != 0) != seen[r.Key] {
				t.Fatalf("wrong order or history: %s", w.Body)
			}
		}
	}
	complete := func(cmd command, want string) {
		t.Helper()
		if cmd.Action != "jump" || cmd.Item != want {
			t.Fatalf("expected jump to %s, got %+v", want, cmd)
		}
		raw, _ := json.Marshal(map[string]any{"opened": want, "full": true})
		if r := h.result("client", pending{Cmd: cmd, Owner: k, Feature: "queue", Origin: cmd.Move.To.Origin}, "", raw); r.Error != "" {
			t.Fatal(r.Error)
		}
		st.Media = want
		h.pump(agent, st)
		if len(agent.Queue) != 0 {
			t.Fatal("fullscreen was already active, must not toggle")
		}
	}
	step := func(action, key string) {
		t.Helper()
		cmd := command{Action: action, ID: "1"}
		if ok, msg := s.step(st, k, &cmd, h.Options); !ok {
			t.Fatal(msg)
		}
		complete(cmd, key)
	}
	all := []videoItem{b, c, d}
	complete(call(command{Action: "playQueued", Item: c.Key}), c.Key)
	check(all, c.Key) // B was skipped, not played.
	st.EndID = "auto"
	st.EndMedia = c.Key
	h.pump(agent, st)
	select {
	case n := <-agent.Queue:
		complete(n.Cmd, d.Key)
	case <-time.After(time.Second):
		t.Fatal("no automatic move")
	}
	check(all, c.Key, d.Key)
	if _, ok := s.nextItem(d.Key); ok {
		t.Fatal("wrapped at end")
	}
	complete(call(command{Action: "playQueued", Item: b.Key}), b.Key)
	check(all, b.Key, c.Key, d.Key)
	step("next", c.Key)
	step("prev", b.Key)
	check(all, b.Key, c.Key, d.Key)
	call(command{Action: "removeItem", Item: b.Key})
	check([]videoItem{c, d}, c.Key, d.Key)
	step("next", c.Key)
	check([]videoItem{c, d}, c.Key, d.Key)
	call(command{Action: "clear"})
	check(nil)
}

func TestRetainedEditsAndDirectCards(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	a, b, c, d := probeRow(1, k), probeRow(2, k), probeRow(3, k), probeRow(4, k)
	st := probeMedia(b.Key)
	s := h.shelf(st.ID)
	s.Items = []videoItem{a, b, c, d}
	s.Now = b
	s.markPlaying(st)
	for _, item := range s.Items {
		s.Known[k+"/popular/"+item.Key] = item
	}
	call := func(action, key string) command {
		t.Helper()
		w := httptest.NewRecorder()
		cmd := command{ID: "1", Action: action, Origin: "popular", Item: key}
		h.localCommand(w, &cmd, k, s, st)
		if w.Code != 200 {
			t.Fatalf("%s: %s", action, w.Body)
		}
		return cmd
	}
	neighbors := func(prev, next string) {
		t.Helper()
		p, _ := s.previousItem()
		n, _ := s.nextItem(st.Media)
		if p.Key != prev || n.Key != next {
			t.Fatalf("previous=%s next=%s expected %s, %s", p.Key, n.Key, prev, next)
		}
	}
	call("insert", d.Key)
	neighbors(a.Key, d.Key)
	call("moveUp", b.Key)
	neighbors("", a.Key)
	call("moveDown", b.Key)
	neighbors(a.Key, d.Key)
	call("removeItem", b.Key)
	neighbors(a.Key, d.Key)
	call("insert", a.Key)
	neighbors("", a.Key)
	if len(s.Items) != 3 {
		t.Fatal("reinsertion duplicated a row")
	}
	s.Items[1].Played = 7
	next := call("openItem", d.Key)
	if next.Move != nil {
		t.Fatal("an unrelated feed card hijacked the queue")
	}
	body, _ := json.Marshal(map[string]string{"opened": d.Key})
	if r := h.result("client", pending{Owner: k, Cmd: next, Feature: "popular", Origin: "popular"}, "", body); r.Error != "" {
		t.Fatal(r.Error)
	}
	st.Media = d.Key
	h.pump(&agent{}, st)
	if !s.PauseQueue || s.Now.Key != "" || s.Items[1].Played != 7 {
		t.Fatal("direct play changed stored history or left the queue running")
	}
	call("enqueue", d.Key)
	if !s.PauseQueue {
		t.Fatal("duplicate resumed an unrelated list")
	}
	f := h.Options
	f.Popular = false
	h.apply(f)
	if len(s.Items) != 0 {
		t.Fatal("revoked played items exposed")
	}
}

func TestAccountClickCancelsInsertionAndNoopPickKeepsQueue(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	a, b, c, d := probeRow(1, k), probeRow(2, k), probeRow(3, k), probeRow(4, k)
	st := probeMedia(b.Key)
	s := h.shelf(st.ID)
	probeWatch(s, k, []videoItem{a, b, c}, h.Options)
	s.Watch.Started = true
	s.Watch.Current = a.Key
	s.Watch.Insert = d
	s.finishMove(&queueMove{Watch: true, From: a, To: b, Owner: k})
	p := pending{Owner: k, Cmd: command{Action: "pick", ID: "1", Source: b.Key, Item: b.Key}}
	if r := h.result("client", p, "", nil); r.Error != "" {
		t.Fatal(r.Error)
	}
	if n, ok := s.nextItem(st.Media); !ok || n.Key != c.Key || !s.accountPlaying() {
		t.Fatal("obsolete insertion or no-op selection lost the account cursor")
	}
}
