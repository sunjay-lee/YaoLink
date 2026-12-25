package desktop

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestCollectionInTemporaryQueue(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	A, B, C, D := probeRow(1, k), probeRow(2, k), probeRow(3, k), probeRow(4, k)
	st := probeMedia(B.Key)
	st.Full = true
	s := h.shelf(st.ID)
	a := &agent{Queue: make(chan pending, 6)}
	s.Items = []videoItem{D, C}
	data, _ := json.Marshal(map[string]any{"source": B.Key, "name": "合集", "season": []videoItem{A, B, C, B}})
	h.remember(s, pending{Owner: k, Cmd: command{Action: "playlist"}}, data)
	start := func(key string) (command, int) {
		cmd := command{Action: "seriesStart", Item: B.Key, Origin: "season", Start: key, ID: st.ID}
		w := httptest.NewRecorder()
		h.localCommand(w, &cmd, k, s, st)
		return cmd, w.Code
	}
	if _, code := start(D.Key); code != 409 {
		t.Fatal("unknown start")
	}
	cmd, code := start(B.Key)
	if code != 200 || cmd.Item != B.Key || cmd.Value != 1 || cmd.Action != "jump" {
		t.Fatal(cmd)
	}
	apply := func(c command) {
		c.ID = "1"
		b, _ := json.Marshal(map[string]string{"opened": c.Item})
		if r := h.result("client", pending{Owner: k, Cmd: c, Feature: "queue", Origin: c.Move.To.Origin}, "", b); r.Error != "" {
			t.Fatal(r.Error)
		}
		st.Media = c.Item
		h.pump(a, st)
	}
	apply(cmd)
	if len(s.Items) != 3 || s.Now.Key != B.Key || s.Items[0].Key != B.Key || s.Items[1].Key != C.Key || s.Items[2].Key != D.Key {
		t.Fatal("wrong order", s.Items)
	}
	for idx, key := range []string{C.Key, D.Key} {
		st.EndID = string(rune('a' + idx))
		st.EndMedia = st.Media
		h.pump(a, st)
		h.pump(a, st)
		if len(a.Queue) != 1 {
			t.Fatal("autoplay once", len(a.Queue))
		}
		p := <-a.Queue
		if p.Cmd.Item != key {
			t.Fatal("unexpected row")
		}
		apply(p.Cmd)
	}
	st.EndID = "final"
	st.EndMedia = D.Key
	h.pump(a, st)
	if len(a.Queue) != 0 {
		t.Fatal("end overflow")
	}
	prev := command{Action: "prev", ID: st.ID}
	if ok, _ := s.step(st, k, &prev, h.Options); !ok || prev.Item != C.Key {
		t.Fatal("previous lost")
	}
	apply(prev)
	f := h.Options
	f.Series = false
	h.apply(f)
	if len(s.Catalog) != 0 || f.allowed("seriesStart") {
		t.Fatal("revoked")
	}
}
func TestCollectionRemovalAndAccountPlan(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	A, B, C, D := probeRow(1, k), probeRow(2, k), probeRow(3, k), probeRow(4, k)
	st := probeMedia(D.Key)
	s := h.shelf(st.ID)
	data, _ := json.Marshal(map[string]any{"source": A.Key, "name": "测试", "season": []videoItem{A, B, C}})
	h.remember(s, pending{Owner: k, Cmd: command{Action: "findSeries"}}, data)
	s.Items = []videoItem{D, B}
	keys := []string{A.Key, B.Key, C.Key}
	apply := func(c command) (command, int) {
		w := httptest.NewRecorder()
		h.localCommand(w, &c, k, s, st)
		return c, w.Code
	}
	c := command{ID: "1", Action: "groupAdd", Item: A.Key, Origin: "season", Keys: keys}
	if _, code := apply(c); code != 200 || len(s.Items) != 4 || s.Items[1].Group != "" || s.Items[2].Group == "" {
		t.Fatal(s.Items)
	}
	apply(c)
	if len(s.Items) != 4 {
		t.Fatal("add duplicate")
	}
	rm := command{Action: "removeMany", Keys: []string{A.Key, C.Key}, Revision: s.Revision + 1}
	if _, code := apply(rm); code != 409 {
		t.Fatal("stale edit")
	}
	rm.Revision = s.Revision
	if _, code := apply(rm); code != 200 || len(s.Items) != 2 || s.Items[1].Key != B.Key {
		t.Fatal("unrelated row lost")
	}
	c.Action = "previewBatch"
	c.Mode = "drop"
	if _, code := apply(c); code != 409 {
		t.Fatal("off by default")
	}
	h.Options.LaterDelete = true
	rev, code := apply(c)
	if code != 200 || rev.Action != "reviewWatch" {
		t.Fatal("no review")
	}
	body, _ := json.Marshal(map[string]any{"actor": "99", "rows": []videoItem{A, C, D}})
	r := h.result("client", pending{Owner: k, Cmd: rev, Feature: "series", Origin: "dropLater"}, "", body)
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	b := s.Plans[k]
	if !slices.Equal(b.Keys, []string{A.Key, C.Key}) {
		t.Fatal("scope")
	}
	step := command{Action: "batchStep", Ticket: b.ID, Item: D.Key}
	if _, code := apply(step); code != 409 {
		t.Fatal("foreign item")
	}
	step.Item = A.Key
	op, code := apply(step)
	if code != 200 || op.Actor != "99" || op.Action != "dropLater" {
		t.Fatal("delete not scoped")
	}
	if _, code := apply(step); code != 409 {
		t.Fatal("replay")
	}
	step.Item = C.Key
	b.Next = time.Now()
	apply(command{Action: "cancelBatch", Ticket: b.ID})
	if _, code := apply(step); code != 409 {
		t.Fatal("cancel ignored")
	}
}
func TestNativeAdvanceAndQueueSelection(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	A, B, C := probeRow(1, k), probeRow(2, k), probeRow(3, k)
	st := probeMedia(A.Key)
	s := h.shelf(st.ID)
	s.Now = A
	s.Items = []videoItem{B}
	probeWatch(s, k, []videoItem{C, A}, h.Options)
	if s.accountPlaying() || s.Now.Key != A.Key {
		t.Fatal("view hijacked playback")
	}
	a := &agent{Queue: make(chan pending, 2)}
	st.EndID = "old"
	st.EndMedia = C.Key
	h.pump(a, st)
	if len(a.Queue) != 0 {
		t.Fatal("native double advance")
	}
	st.EndID = "fresh"
	st.EndMedia = A.Key
	h.pump(a, st)
	if len(a.Queue) != 1 || (<-a.Queue).Cmd.Item != B.Key {
		t.Fatal("queue switched while browsing")
	}
}

func TestRemoveActiveWatchRowKeepsProgress(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	a, b, c, d := probeRow(1, k), probeRow(2, k), probeRow(3, k), probeRow(4, k)
	st := probeMedia(b.Key)
	s := h.shelf(st.ID)
	probeWatch(s, k, []videoItem{a, b, c, d}, h.Options)
	s.Watch.accept(&queueMove{To: b})
	for _, remaining := range [][]videoItem{{a, c, d}, {a, d}} {
		if res := probeWatch(s, k, remaining, h.Options); res.Error != "" {
			t.Fatal(res.Error)
		}
		h.pump(&agent{}, st)
		next, ok := s.nextItem(b.Key)
		if !s.accountPlaying() || !ok || next.Key != remaining[1].Key {
			t.Fatal("lost next after removal", next)
		}
		prev, ok := s.Watch.step(b.Key, true)
		if !ok || prev.Key != a.Key {
			t.Fatal("lost previous")
		}
	}
	probeWatch(s, k, []videoItem{}, h.Options)
	if s.accountPlaying() || !s.PauseQueue {
		t.Fatal("empty watch list started another queue")
	}
}

func TestCollectionMaximumAndAtomicity(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	st := probeMedia(probeRow(3001, k).Key)
	s := h.shelf(st.ID)
	rows := make([]videoItem, maxQueue)
	for i := range rows {
		rows[i] = probeRow(i+1, k)
	}
	keys := seriesKeys(rows)
	data, _ := json.Marshal(map[string]any{"source": rows[0].Key, "season": rows})
	h.remember(s, pending{Owner: k, Cmd: command{Action: "findSeries"}}, data)
	exec := func(c command) int { w := httptest.NewRecorder(); h.localCommand(w, &c, k, s, st); return w.Code }
	s.Items = []videoItem{probeRow(2222, k)}
	req := command{Action: "groupAdd", Item: rows[0].Key, Origin: "season", Keys: keys}
	if exec(req) != 409 || len(s.Items) != 1 {
		t.Fatal("over limit append was not atomic")
	}
	s.Items = nil
	if exec(req) != 200 || len(s.Items) != maxQueue {
		t.Fatal("max capacity not usable")
	}
	rm := command{Action: "removeMany", Keys: append(slices.Clone(keys), st.Media), Revision: s.Revision}
	if exec(rm) != 409 || len(s.Items) != maxQueue {
		t.Fatal("foreign key removed valid items")
	}
	rm.Keys = keys
	if exec(rm) != 200 || len(s.Items) != 0 {
		t.Fatal("expected complete removal")
	}
}
func TestAccountBatchBoundToClientTimeAndGrant(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	other := paired(t, h, lan)
	h.Options.Later = true
	h.Options.LaterDelete = true
	a := probeRow(1, k)
	st := probeMedia(a.Key)
	s := h.shelf(st.ID)
	b := &batchPlan{ID: token(), Action: "dropLater", Actor: "19", Keys: []string{a.Key}, Until: time.Now().Add(time.Minute)}
	s.Plans = map[string]*batchPlan{k: b}
	try := func(who string) int {
		w := httptest.NewRecorder()
		c := command{Action: "batchStep", Ticket: b.ID, Item: a.Key}
		h.localCommand(w, &c, who, s, st)
		return w.Code
	}
	if try(other) != 409 {
		t.Fatal("device isolation failed")
	}
	b.Until = time.Now().Add(-time.Second)
	if try(k) != 409 {
		t.Fatal("expired ticket")
	}
	b.Until = time.Now().Add(time.Minute)
	b.Next = time.Now().Add(time.Second)
	if try(k) != 409 {
		t.Fatal("rate guard")
	}
	b.Next = time.Time{}
	f := h.Options
	f.LaterDelete = false
	h.apply(f)
	f.LaterDelete = true
	h.apply(f)
	if try(k) != 409 {
		t.Fatal("grant toggle resurrected old ticket")
	}
}
