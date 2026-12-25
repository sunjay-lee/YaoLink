package desktop

import (
	"encoding/json"
	"fmt"
	"testing"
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
		for i, row := range s.Watch.Rows {
			if s.Watch.index(row.Key) != i {
				t.Fatal("account order changed")
			}
			st := probeMedia(row.Key)
			st.NativeWatch = true
			for _, action := range []string{"prev", "next"} {
				c := command{Action: action, Item: "untrusted"}
				if ok, why := s.step(st, k, &c, h.Options); !ok || c.Item != "" || c.Action != action || !c.NativeWatch || c.Source != row.Key {
					t.Fatalf("n=%d, index=%d, action=%s: %s", n, i, action, why)
				}
				s.InFlight = nil
			}
		}
		t.Logf("%d rows, %d native forward/back requests incl. ends", n, n*2)
	}
}
