package desktop

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func probeRow(i int, owner string) videoItem {
	return videoItem{Key: fmt.Sprintf("BV%010d:1", i), Title: fmt.Sprintf("row %d", i), owner: owner, Origin: "popular"}
}
func probeMedia(key string) state {
	return state{ID: "client/1", Site: "哔哩哔哩", Media: key, LibraryCap: true, FeedCap: true, Ready: true, ListCap: true}
}
func probeWatch(s *shelf, k string, rows []videoItem, f options) answer {
	body, _ := json.Marshal(map[string]any{"rows": rows})
	return s.accountResult(pending{Owner: k, Cmd: command{Action: "watchQueue", ModeVersion: s.ModeVersion}}, body, f)
}
func TestProbeLong(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	s := h.shelf("client/1")
	all := make([]videoItem, 1001)
	for i := range all {
		all[i] = probeRow(i+1, k)
	}
	for _, n := range []int{0, 1, 2, 20, 21, 593, 1000, 1001} {
		r := probeWatch(s, k, all[:n], h.Options)
		if n == 1001 {
			if r.Error == "" || len(s.Watch.Rows) != 1000 {
				t.Fatal("unbounded or destructive refresh")
			}
			t.Logf("rejected 1001, preserved previous %d", len(s.Watch.Rows))
			continue
		}
		if r.Error != "" || len(s.Watch.Rows) != n {
			t.Fatalf("n=%d, %s", n, r.Error)
		}
		q := s.Watch
		checks := 0
		for i, row := range q.Rows {
			for _, prev := range []bool{true, false} {
				j := i + 1
				if prev {
					j = i - 1
				}
				v, ok := q.step(row.Key, prev)
				if ok != (j >= 0 && j < n) || ok && v.Key != all[j].Key {
					t.Fatalf("n=%d, index %d, prev=%v", n, i, prev)
				}
				checks++
			}
		}
		t.Logf("%d rows, %d forward/back incl. ends", n, checks)
	}
}
func TestProbeAckLost(t *testing.T) {
	for _, scenario := range []string{"explicit-error", "bad-reply", "target-ready", "timeout"} {
		t.Run(scenario, func(t *testing.T) {
			h, lan := fixture()
			k := paired(t, h, lan)
			A, B, C := probeRow(1, k), probeRow(2, k), probeRow(3, k)
			st := probeMedia(A.Key)
			s := h.shelf(st.ID)
			a := &agent{Queue: make(chan pending, 10)}
			s.Items = []videoItem{B, C}
			c := command{Action: "next", ID: "1"}
			if ok, why := s.step(st, k, &c, h.Options); !ok {
				t.Fatal(why)
			}
			p := pending{Owner: k, Cmd: c, Feature: "queue", Origin: "popular"}
			if ok, _ := s.step(st, k, &command{Action: "next"}, h.Options); ok {
				t.Fatal("double next dispatched")
			}
			body, _ := json.Marshal(map[string]string{"opened": B.Key})
			why := ""
			if scenario == "explicit-error" {
				why = "cancelled"
			}
			if scenario == "bad-reply" {
				body = []byte("{}")
			}
			r := h.result("client", p, why, body)
			if scenario == "explicit-error" || scenario == "bad-reply" {
				if r.Error == "" || len(s.Items) != 2 || s.Items[0].Key != B.Key {
					t.Fatal("rejected jump lost a row")
				}
				return
			}
			if r.Error != "" || s.Follow == nil {
				t.Fatal(r.Error)
			}
			if scenario == "timeout" {
				s.Follow.Until = time.Now().Add(-time.Second)
			} else {
				st.Media = B.Key
			}
			h.pump(a, st)
			v, _ := s.nextItem(st.Media)
			t.Logf("player=%s, localNow=%s, waiting=%d, next=%s, notice=%s", st.Media, s.Now.Key, len(s.Items), v.Key, s.Notice)
			if scenario == "timeout" && v.Key != B.Key {
				t.Errorf("target B was consumed even though only A ever played")
			}
			if scenario == "target-ready" && (s.Now.Key != B.Key || v.Key != C.Key) {
				t.Error("wrong next after loading")
			}
		})
	}
}
func TestProbeInterlude(t *testing.T) {
	for _, i := range []int{4, 2} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			h, lan := fixture()
			k := paired(t, h, lan)
			h.Options.Later = true
			A, B, C, X := probeRow(1, k), probeRow(2, k), probeRow(3, k), probeRow(i, k)
			st := probeMedia(A.Key)
			s := h.shelf(st.ID)
			if a := probeWatch(s, k, []videoItem{A, B, C}, h.Options); a.Error != "" {
				t.Fatal(a.Error)
			}
			s.Watch.Started = true
			s.Known[k+"/popular/"+X.Key] = X
			w := httptest.NewRecorder()
			h.localCommand(w, &command{Action: "insert", Origin: "popular", Item: X.Key}, k, s, st)
			if w.Code != 200 {
				t.Fatal(w.Body.String())
			}
			a := &agent{Queue: make(chan pending, 10)}
			st.EndID = "endA"
			st.EndMedia = A.Key
			h.pump(a, st)
			if len(a.Queue) != 1 {
				t.Fatal("missing interlude")
			}
			p := <-a.Queue
			if p.Cmd.Item != X.Key {
				t.Fatal("not the requested insertion")
			}
			payload, _ := json.Marshal(map[string]string{"opened": X.Key})
			if r := h.result("client", p, "", payload); r.Error != "" {
				t.Fatal(r.Error)
			}
			st.Media = X.Key
			h.pump(a, st)
			st.EndID = "endX"
			st.EndMedia = X.Key
			h.pump(a, st)
			if len(a.Queue) != 1 {
				t.Fatal("missing followup")
			}
			n := <-a.Queue
			t.Logf("auto from 1 -> %s -> %s", X.Key, n.Cmd.Item)
			want := B.Key
			if X.Key == B.Key {
				want = C.Key
			}
			if n.Cmd.Item != want {
				t.Errorf("expected %s, got %s", want, n.Cmd.Item)
			}
		})
	}
}
func TestProbeSharedRefresh(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	h.Devices["second"] = device{ID: "test-web"}
	s := h.shelf("client/1")
	rows := []videoItem{probeRow(1, k), probeRow(2, k)}
	if a := probeWatch(s, k, rows, h.Options); a.Error != "" {
		t.Fatal(a.Error)
	}
	s.Watch.Started = true
	if a := probeWatch(s, "second", rows, h.Options); a.Error != "" {
		t.Fatal(a.Error)
	}
	t.Logf("owner changed on refresh=%t", s.Watch.Owner != k)
	h.revoke("second")
	_, ok := h.Devices[k]
	t.Logf("first device paired=%t, account queue retained=%t", ok, s.Watch != nil)
	if s.Watch == nil {
		t.Errorf("an observer refresh followed by observer revocation ended playback mode")
	}
}
func TestProbeEarlyEnd(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	A, B, C := probeRow(1, k), probeRow(2, k), probeRow(3, k)
	st := probeMedia(A.Key)
	s := h.shelf(st.ID)
	a := &agent{Queue: make(chan pending, 10)}
	s.Items = []videoItem{B, C}
	c := command{Action: "next", ID: "1"}
	if ok, why := s.step(st, k, &c, h.Options); !ok {
		t.Fatal(why)
	}
	p := pending{Owner: k, Cmd: c, Feature: "queue", Origin: "popular"}
	body, _ := json.Marshal(map[string]string{"opened": B.Key})
	if r := h.result("client", p, "", body); r.Error != "" {
		t.Fatal(r.Error)
	}
	st.Media = B.Key
	st.Ready = false
	st.EndID = "Bend"
	st.EndMedia = B.Key
	h.pump(a, st)
	st.Ready = true
	h.pump(a, st)
	h.pump(a, st)
	t.Logf("after delayed ready auto commands=%d, pending rows=%d", len(a.Queue), len(s.Items))
	if len(a.Queue) != 1 || (<-a.Queue).Cmd.Item != C.Key {
		t.Error("ended event was forgotten before ready")
	}
}

func TestProbePausedEnd(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	A, B, C := probeRow(1, k), probeRow(2, k), probeRow(3, k)
	st := probeMedia(A.Key)
	s := h.shelf(st.ID)
	a := &agent{Queue: make(chan pending, 10)}
	s.Items = []videoItem{B, C}
	c := command{Action: "next", ID: "1"}
	if ok, why := s.step(st, k, &c, h.Options); !ok {
		t.Fatal(why)
	}
	p := pending{Owner: k, Cmd: c, Feature: "queue", Origin: "popular"}
	body, _ := json.Marshal(map[string]string{"opened": B.Key})
	if r := h.result("client", p, "", body); r.Error != "" {
		t.Fatal(r.Error)
	}
	st.Media = B.Key
	st.Ready = false
	st.EndID = "Bend"
	st.EndMedia = B.Key
	st.Paused = true
	h.pump(a, st)
	st.Ready = true
	h.pump(a, st)
	h.pump(a, st)
	if len(a.Queue) != 1 {
		t.Fatalf("unexpected actions %d", len(a.Queue))
	}
	next := <-a.Queue
	t.Logf("paused + ended, action %s, item %q", next.Cmd.Action, next.Cmd.Item)
	if next.Cmd.Item != C.Key {
		t.Error("did not advance from ended video")
	}
}
