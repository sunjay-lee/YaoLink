package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const feedClient = "012345678901234567890123"

func postFeedBridge(t *testing.T, h *hub, fields map[string]any, status int) *httptest.ResponseRecorder {
	t.Helper()
	if fields["client"] == nil {
		fields["client"] = feedClient
	}
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	w := request(h.handler(nil), "bridge", string(body), "", func(r *http.Request) {
		r.RemoteAddr = "127.0.0.1:3456"
		r.Host = control
		r.Header.Set("Origin", "chrome-extension://test")
	})
	if w.Code != status {
		t.Fatalf("bridge: want %d, got %d %s", status, w.Code, w.Body.String())
	}
	return w
}

// A slow list must not receive a control command in its reply or roll back
// the player snapshot that arrived while the list was loading.
func TestDetachedFeedDuringPlayback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, lan := fixture()
		owner := paired(t, h, lan)
		a := &agent{Queue: make(chan pending, 4), Waiting: map[string]pending{}}
		h.Agents[feedClient] = a
		queue := func(action string) pending {
			p := pending{Owner: owner, Cmd: command{ID: "5", Action: action}, Key: token(),
				Reply: make(chan answer, 1), Until: time.Now().Add(3 * time.Second)}
			a.Queue <- p
			return p
		}
		st := probeMedia("BV0000000001:1")
		st.ID = "5"
		poll := func(version, ack, want string, detached bool) time.Duration {
			t.Helper()
			start := time.Now()
			w := postFeedBridge(t, h, map[string]any{"version": version, "tabs": []state{st}, "key": ack, "data": json.RawMessage(testRows)}, 200)
			var x struct {
				Key        string
				ResultOnly bool
			}
			if json.Unmarshal(w.Body.Bytes(), &x) != nil || x.Key != want || x.ResultOnly != detached {
				t.Fatal("unexpected bridge response", w.Body.String())
			}
			return time.Since(start)
		}
		const version = "3.1.5"
		idle := poll(version, "", "", false)
		read := queue("popular")
		poll(version, "", read.Key, true)
		time.Sleep(3100 * time.Millisecond) // beyond the original dispatch deadline
		next := queue("next")
		// Even a normal poll carrying the same key cannot finish a detached read.
		poll(version, read.Key, next.Key, false)
		st.Media = "BV0000000002:2"
		fast := poll(version, next.Key, "", false)
		if fast >= idle || len(next.Reply) != 1 || len(read.Reply) != 0 {
			t.Fatal("control did not complete on the accelerated path", fast, idle)
		}
		seen := a.Seen
		time.Sleep(time.Second)
		toggle := queue("toggle")
		reply := map[string]any{"resultOnly": true, "key": read.Key, "data": json.RawMessage(testRows)}
		w := postFeedBridge(t, h, reply, 200)
		if strings.TrimSpace(w.Body.String()) != "true" || len(read.Reply) != 1 || len(a.Queue) != 1 ||
			len(a.Waiting) != 0 || !a.Seen.Equal(seen) || a.Version != version || len(a.Tabs) != 1 || a.Tabs[0].Media != st.Media {
			t.Fatal("detached reply affected the player or consumed another command")
		}
		if r := <-read.Reply; r.Error != "" || !strings.Contains(string(r.Data), "BV0000000001") {
			t.Fatal("list did not reach its requester")
		}
		postFeedBridge(t, h, reply, 409)
		poll(version, "", toggle.Key, false)
		time.Sleep(4 * time.Second)
		if got := poll(version, toggle.Key, "", false); got != idle {
			t.Fatal("fast polling did not stop", got)
		}
		// Legacy extensions must still deliver feed results on their next poll.
		old := queue("ranking")
		poll("legacy", "", old.Key, false)
		reply["key"] = old.Key
		postFeedBridge(t, h, reply, 409)
		poll("legacy", old.Key, "", false)
		if len(old.Reply) != 1 || (<-old.Reply).Error != "" {
			t.Fatal("lost in-band reply")
		}
	})
}

func TestDetachedFeedValidation(t *testing.T) {
	h, lan := fixture()
	owner := paired(t, h, lan)
	p := pending{Owner: owner, ResultOnly: true, Cmd: command{ID: "5", Action: "popular"},
		Key: token(), Until: time.Now().Add(time.Minute), Reply: make(chan answer, 1)}
	a := &agent{Waiting: map[string]pending{p.Key: p}}
	h.Agents[feedClient] = a
	for _, fields := range []map[string]any{
		{"client": strings.Repeat("b", 24)}, {"key": ""}, {"key": token()},
		{"tabs": []state{{ID: "5"}}}, {"closed": []uint32{5}}, {"trigger": "test"},
	} {
		fields["resultOnly"] = true
		if fields["key"] == nil {
			fields["key"] = p.Key
		}
		postFeedBridge(t, h, fields, 409)
	}
	reply := map[string]any{"resultOnly": true, "key": p.Key, "data": json.RawMessage(testRows)}
	expired := p
	expired.Until = time.Now().Add(-time.Second)
	a.Waiting[p.Key] = expired
	postFeedBridge(t, h, reply, 409)
	for _, action := range []string{"jump", "pick", "next", "prev", "playlist", "findSeries", "watchQueue", "reviewWatch", "addLater", "dropLater"} {
		bad := p
		bad.Cmd.Action = action
		a.Waiting[p.Key] = bad
		postFeedBridge(t, h, reply, 409)
	}
	if len(h.Agents) != 1 || len(a.Waiting) != 1 || len(p.Reply) != 0 {
		t.Fatal("invalid callback changed bridge state")
	}
	a.Waiting[p.Key] = p
	h.revoke(owner)
	postFeedBridge(t, h, reply, 200)
	if len(p.Reply) != 1 {
		t.Fatal("missing revocation response")
	}
	if r := <-p.Reply; r.Error == "" || len(r.Data) > 0 || len(h.shelf(feedClient+"/5").Known) > 0 {
		t.Fatal("list leaked after revocation")
	}
}

func TestDetachedFeedTabClosed(t *testing.T) {
	h, lan := fixture()
	owner := paired(t, h, lan)
	a := &agent{Queue: make(chan pending, 1), Waiting: map[string]pending{}}
	h.Agents[feedClient] = a
	waiting := func(tab string) pending {
		p := pending{Owner: owner, ResultOnly: true, Cmd: command{ID: tab, Action: "popular"},
			Key: token(), Until: time.Now().Add(time.Minute), Reply: make(chan answer, 1)}
		a.Waiting[p.Key] = p
		h.shelf(feedClient + "/" + tab)
		return p
	}
	closed, open := waiting("5"), waiting("6")
	a.Queue <- pending{Owner: owner, Cmd: command{ID: "6", Action: "next"}, Key: token(),
		Until: time.Now().Add(time.Minute), Reply: make(chan answer, 1)}
	postFeedBridge(t, h, map[string]any{"closed": []uint32{5}, "tabs": []state{{ID: "6"}}}, 200)
	if len(closed.Reply) != 1 || (<-closed.Reply).Error == "" || len(open.Reply) != 0 {
		t.Fatal("only the closed tab's read should have been cancelled")
	}
	reply := map[string]any{"resultOnly": true, "key": closed.Key, "data": json.RawMessage(testRows)}
	postFeedBridge(t, h, reply, 409)
	if h.Shelves[feedClient+"/5"] != nil {
		t.Fatal("late callback recreated a closed tab")
	}
	reply["key"] = open.Key
	postFeedBridge(t, h, reply, 200)
	if len(open.Reply) != 1 || (<-open.Reply).Error != "" {
		t.Fatal("other tab's result was lost")
	}
}

func TestOnlyAutomaticErrorsAreBroadcast(t *testing.T) {
	h, lan := fixture()
	owner := paired(t, h, lan)
	s := h.shelf("client/1")
	p := pending{Owner: owner, Cmd: command{ID: "1", Action: "toggle"}}
	if r := h.result("client", p, "request failed", nil); r.Error != "request failed" || s.Notice != "" {
		t.Fatal("synchronous failure should only reach the requester")
	}
	a := &agent{Queue: make(chan pending, 1)}
	if !h.dispatchAuto(a, "1", command{Action: "play", Source: "BV0000000001:1"}, owner, "popular", "popular") {
		t.Fatal("automatic play not dispatched")
	}
	h.result("client", <-a.Queue, "automatic play failed", nil)
	if s.Notice != "automatic play failed" {
		t.Fatal("silent failure during automatic play")
	}
}
