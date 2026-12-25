package desktop

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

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
	s.Watch = &watchList{Actor: "19"}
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

func TestDirectAccountManagement(t *testing.T) {
	h, lan := fixture()
	owner := paired(t, h, lan)
	h.Options.Later = true
	h.Options.LaterDelete = true
	h.Options.Lists = false
	h.Options.Series = false
	st := probeMedia("BV0000000001:1")
	s := h.shelf(st.ID)
	rows := []videoItem{probeRow(1, owner), probeRow(2, owner), probeRow(3, owner)}
	payload := func(actor string, v []videoItem) []byte {
		data, _ := json.Marshal(map[string]any{"rows": v, "actor": actor, "verified": true})
		return data
	}
	snapshot := payload("123456789", rows)
	read := func() {
		r := s.accountResult(pending{Owner: owner, Cmd: command{Action: "watchQueue", ModeVersion: s.ModeVersion}}, snapshot, h.Options)
		if r.Error != "" || strings.Contains(string(r.Data), "123456789") {
			t.Fatal("snapshot error or viewer disclosure")
		}
	}
	read()
	for _, actor := range []string{"", "9999"} {
		c := command{Action: "dropLater", Actor: "123456789", Item: rows[0].Key}
		r := s.accountResult(pending{Owner: owner, Cmd: c}, payload(actor, rows[1:]), h.Options)
		if r.Error == "" || len(s.Watch.Rows) != len(rows) {
			t.Fatal("account change accepted on write readback")
		}
	}
	revision := s.Revision
	read()
	if s.Revision != revision {
		t.Fatal("unchanged refresh invalidated selection")
	}
	preview := func(keys []string, rev uint64, mode string, ok bool) pending {
		w := httptest.NewRecorder()
		c := command{Action: "previewBatch", Origin: "watchQueue", Keys: keys, Revision: rev, Mode: mode, ID: "1"}
		done, feat, origin := h.localCommand(w, &c, owner, s, st)
		if ok == done || (ok && (c.Action != "reviewWatch" || feat != "watchQueue" || origin != "dropLater")) {
			t.Fatalf("bad validation: %v %d", keys, w.Code)
		}
		return pending{Owner: owner, Cmd: c, Feature: feat, Origin: origin}
	}
	picks := []string{rows[2].Key, rows[0].Key}
	preview(picks, revision-1, "drop", false)
	preview(picks, revision, "add", false)
	preview([]string{rows[0].Key, rows[0].Key}, revision, "drop", false)
	preview([]string{rows[0].Key, probeRow(777, owner).Key}, revision, "drop", false)
	h.Options.LaterDelete = false
	preview(picks, revision, "drop", false)
	h.Options.LaterDelete = true
	p := preview(picks, revision, "drop", true)
	if h.result("client", p, "", payload("555", rows)).Error == "" || s.Plans[owner] != nil {
		t.Fatal("viewer switch permitted")
	}
	p = preview(picks, revision, "drop", true)
	r := h.result("client", p, "", snapshot)
	var plan struct {
		Ticket string
		Keys   []string
	}
	if json.Unmarshal(r.Data, &plan) != nil || len(plan.Keys) != 2 || plan.Keys[0] != rows[0].Key || plan.Keys[1] != rows[2].Key || len(plan.Ticket) != 48 || strings.Contains(string(r.Data), "123456789") {
		t.Fatal(r.Error, string(r.Data))
	}
	step := func(key string, ok bool) pending {
		w := httptest.NewRecorder()
		c := command{ID: "1", Action: "batchStep", Ticket: plan.Ticket, Item: key}
		done, feat, origin := h.localCommand(w, &c, owner, s, st)
		if done == ok || ok && (c.Action != "dropLater" || c.Actor != "123456789" || feat != "watchQueue") {
			t.Fatalf("step %v %d", key, w.Code)
		}
		return pending{Owner: owner, Cmd: c, Feature: feat, Origin: origin}
	}
	step(rows[1].Key, false)
	step(rows[2].Key, false)
	p = step(rows[0].Key, true)
	step(rows[0].Key, false)
	// Simulate part of the 900 ms guard having elapsed during verification.
	s.Plans[owner].Next = time.Now().Add(600 * time.Millisecond)
	type update struct {
		Verified bool
		WaitMS   *int
		Watch    *struct {
			Rows     []videoItem
			Revision uint64
			Native   bool
		}
	}
	var first, final update
	r = h.result("client", p, "", payload("123456789", rows[1:]))
	if !h.permitted(p) || r.Error != "" || json.Unmarshal(r.Data, &first) != nil || !first.Verified ||
		first.WaitMS == nil || *first.WaitMS <= 0 || *first.WaitMS > 615 || first.Watch != nil || strings.Contains(string(r.Data), "123456789") {
		t.Fatal("expected only the remaining delay after the intermediate write", r.Error, string(r.Data))
	}
	step(rows[2].Key, false)
	s.Plans[owner].Next = time.Time{}
	p = step(rows[2].Key, true)
	r = h.result("client", p, "", payload("123456789", rows[1:2]))
	if r.Error != "" || len(s.Watch.Rows) != 1 || s.Watch.Rows[0].Key != rows[1].Key {
		t.Fatal("wrong rows removed")
	}
	if json.Unmarshal(r.Data, &final) != nil || !final.Verified || final.WaitMS != nil || final.Watch == nil ||
		!final.Watch.Native || final.Watch.Revision != s.Revision || len(final.Watch.Rows) != 1 ||
		final.Watch.Rows[0].Key != rows[1].Key || strings.Contains(string(r.Data), "123456789") {
		t.Fatal("final write must include the verified queue without account identifiers", string(r.Data))
	}
	step(rows[2].Key, false)
}
func TestCollectionPreview(t *testing.T) {
	h, lan := fixture()
	owner := paired(t, h, lan)
	h.Options.Later = true
	h.Options.LaterWrite = true
	h.Options.LaterDelete = true
	st := probeMedia("BV0000000001:1")
	s := h.shelf(st.ID)
	catalog := []byte("{\"source\":\"BV0000000001:1\",\"parts\":[{\"key\":\"BV0000000001:1\"},{\"key\":\"BV0000000001:2\"}],\"season\":[{\"key\":\"BV0000000001:1\"},{\"key\":\"BV0000000002:1\"},{\"key\":\"BV0000000003:1\"}]}")
	h.remember(s, pending{Owner: owner, Cmd: command{Action: "playlist"}}, catalog)
	for _, tt := range []struct {
		kind, mode string
		keys, want []string
	}{
		{"parts", "drop", []string{st.Media, "BV0000000001:2"}, []string{st.Media}},
		{"season", "add", []string{st.Media, "BV0000000002:1", "BV0000000003:1"}, []string{"BV0000000003:1", "BV0000000002:1"}},
		{"season", "drop", []string{"BV0000000002:1"}, []string{}},
		{"season", "add", []string{"BV0000009999:1"}, nil},
	} {
		c := command{ID: "1", Action: "previewBatch", Mode: tt.mode, Origin: tt.kind, Keys: tt.keys, Item: st.Media}
		w := httptest.NewRecorder()
		done, feat, origin := h.localCommand(w, &c, owner, s, st)
		if tt.want == nil {
			if !done || w.Code != 409 {
				t.Fatal("outside collection")
			}
			continue
		}
		if done || feat != "series" {
			t.Fatal(w.Body)
		}
		p := pending{Cmd: c, Owner: owner, Feature: feat, Origin: origin}
		r := h.result("client", p, "", []byte("{\"actor\":\"15\",\"rows\":[{\"key\":\"BV0000000001:1\"}]}"))
		if r.Error != "" || strings.Join(s.Plans[owner].Keys, ",") != strings.Join(tt.want, ",") {
			t.Fatal("unexpected selection", tt, r.Error)
		}
		cancel := command{Action: "cancelBatch", Ticket: s.Plans[owner].ID}
		h.localCommand(w, &cancel, owner, s, st)
		if s.Plans[owner] != nil {
			t.Fatal("canceled ticket can be replayed")
		}
	}
}
