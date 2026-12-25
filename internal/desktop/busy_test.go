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

// A worker can be waiting on the previous category (5.3s per fetch). A
// queued read must survive that wait. Old controls must never fire later.
func TestSlowListBeforeRanking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		defer time.Sleep(16 * time.Second) // virtual time, drains requests if an assertion fails
		h, lan := fixture()
		k := paired(t, h, lan)
		const id = "012345678901234567890123"
		st := state{ID: "9", Site: "哔哩哔哩", Ready: true, LibraryCap: true, FeedCap: true}
		agent := &agent{Seen: time.Now(), Queue: make(chan pending, 4), Waiting: map[string]pending{}}
		agent.Tabs = []state{st}
		agent.Tabs[0].ID = id + "/9"
		h.Agents[id] = agent
		send := func(cmd string) <-chan *httptest.ResponseRecorder {
			ch := make(chan *httptest.ResponseRecorder, 1)
			go func() { ch <- request(lan, "cmd", `{"ID":"`+id+`/9",`+cmd+`}`, k, nil) }()
			synctest.Wait()
			return ch
		}
		bridge := func(key string) (command, string) {
			body, _ := json.Marshal(map[string]any{"Client": id, "Tabs": []state{st}, "Key": key, "Data": json.RawMessage(testRows)})
			w := request(h.handler(nil), "bridge", string(body), "", func(r *http.Request) {
				r.RemoteAddr = "127.0.0.1:3456"
				r.Host = control
				r.Header.Set("Origin", "chrome-extension://test")
			})
			var x struct {
				Key string
				Cmd command
			}
			if err := json.Unmarshal(w.Body.Bytes(), &x); err != nil {
				t.Fatal(err)
			}
			return x.Cmd, x.Key
		}
		popular := send(`"Action":"popular","Value":1`)
		_, first := bridge("")
		stale := send(`"Action":"toggle"`)
		rank := send(`"Action":"ranking","Value":1,"Item":"0"`)
		time.Sleep(4200 * time.Millisecond)
		cmd, key := bridge(first)
		if key == "" || cmd.Action != "ranking" {
			t.Fatal("lost ranking behind slower fetch", cmd.Action)
		}
		if w := <-popular; w.Code != 200 {
			t.Fatal("popular", w.Code)
		}
		if w := <-stale; w.Code != 409 {
			t.Fatal("sent a stale play/pause", w.Code)
		}
		time.Sleep(5100 * time.Millisecond)
		bridge(key)
		if w := <-rank; w.Code != 200 || !strings.Contains(w.Body.String(), "BV0000000001") {
			t.Fatal("ranking", w.Code)
		}
	})
}
