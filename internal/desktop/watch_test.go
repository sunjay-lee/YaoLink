package desktop

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNativeWatchRequiresTheRightDocument(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	row := probeRow(1, k)
	st := probeMedia(row.Key)
	st.Full = true
	s := h.shelf(st.ID)
	h.remember(s, pending{Owner: k, Cmd: command{Action: "popular"}}, []byte(testRows))
	a := &agent{Queue: make(chan pending, 8)}
	data := json.RawMessage(`{"rows":[{"key":"BV0000000001:1","title":"Example","oid":"1234567890123456789"}]}`)
	if res := s.accountResult(pending{Owner: k, Cmd: command{Action: "watchQueue"}}, data, h.Options); res.Error != "" || strings.Contains(string(res.Data), "1234567890123456789") {
		t.Fatalf("private locator leaked or read failed: %s", res.Error)
	}
	for _, native := range []bool{true, false} {
		act := "openItem"
		if native {
			act = "playWatch"
		}
		c := command{ID: "1", Action: act, Item: row.Key, Origin: "popular"}
		done, feature, origin := h.localCommand(httptest.NewRecorder(), &c, k, s, st)
		if done || c.NativeWatch != native || (native && c.WatchOID != "1234567890123456789") || (!native && c.WatchOID != "") {
			t.Fatalf("untrusted source or locator %+v", c)
		}
		resp := json.RawMessage(`{"opened":"BV0000000001:1","full":true}`)
		if r := h.result("client", pending{Owner: k, Cmd: c, Feature: feature, Origin: origin}, "", resp); r.Error != "" {
			t.Fatal(r.Error)
		}
		h.pump(a, st)
		if !s.busy() {
			t.Fatal("same BV from old document committed early")
		}
		st.NativeWatch = native
		st.Ready = false
		h.pump(a, st)
		if !s.busy() {
			t.Fatal("committed unready target")
		}
		st.Ready = true
		h.pump(a, st)
		if s.busy() || len(a.Queue) > 0 || len(s.Watch.Rows) != 1 {
			t.Fatal("incorrect source, redundant fullscreen, or snapshot lost")
		}
	}
}

func TestNativeTransportDoesNotGuessOnTimeout(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	row := probeRow(1, k)
	st := probeMedia(row.Key)
	st.NativeWatch = true
	s := h.shelf(st.ID)
	probeWatch(s, k, []videoItem{row, probeRow(2, k)}, h.Options)

	a := &agent{Queue: make(chan pending, 8)}
	for _, msg := range []string{"按钮不可用", ""} {
		c := command{Action: "next", ID: "1", Item: "BV9999999999:1"}
		if ok, why := s.step(st, k, &c, h.Options); !ok || !c.NativeWatch || c.Item != "" {
			t.Fatal("step failed", why)
		}
		if ok, _ := s.step(st, k, &command{Action: "prev"}, h.Options); ok {
			t.Fatal("duplicate native action")
		}
		result := h.result("client", pending{Owner: k, Cmd: c, Feature: "watchQueue", Origin: "watchQueue"}, msg, nil)
		if result.Error != msg {
			t.Fatal(result.Error)
		}
		if msg == "" {
			h.pump(a, st)
			if !s.busy() {
				t.Fatal("cleared pending step on old status")
			}
			s.Follow.Until = time.Now().Add(-time.Second)
		}
		h.pump(a, st)
		if s.busy() || s.Watch == nil || len(a.Queue) != 0 {
			t.Fatal("native action was retried, kept busy or lost the account snapshot")
		}
		// A direct rejection was already checked on the command response above.
		// Only a later timeout needs to surface on a player snapshot.
		if msg != "" && s.Notice != "" {
			t.Fatal("duplicate notification for rejected step", s.Notice)
		}
		if msg == "" && s.Notice != "未确认新视频，请检查电脑播放器" {
			t.Fatal("asynchronous timeout not reported", s.Notice)
		}
	}
}

func TestPCNativeQueuePrivacy(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	st := probeMedia(probeRow(2, k).Key)
	st.NativeWatch, st.WatchIndex, st.WatchTotal = true, 3, 120
	h.Agents["client"] = &agent{Seen: time.Now(), Tabs: []state{st}}
	for _, allow := range []bool{true, false} {
		h.Options.Later = allow
		w := httptest.NewRecorder()
		h.mobileState(w, k)
		var data struct{ Tabs []state }
		if json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data.Tabs) != 1 {
			t.Fatal("bad state")
		}
		row := data.Tabs[0]
		if allow && (!row.NativeWatch || row.WatchTotal != 120 || row.WatchIndex != 3) {
			t.Fatal("lost PC source")
		}
		if !allow && (row.NativeWatch || row.WatchIndex != 0 || row.WatchTotal != 0) {
			t.Fatal("account count exposed while disabled")
		}
	}
}
func TestOldCommandsRejectedAndNativeEnd(t *testing.T) {
	h, lan := fixture()
	k := paired(t, h, lan)
	h.Options.Later = true
	h.Options.LaterDelete = true
	for _, act := range []string{"useTemp", "queue", "enqueue", "playQueued", "moveUp", "insert", "clear", "seriesStart", "removeItem", "removeMany", "groupAdd", "dropLater", "reviewWatch"} {
		payload, _ := json.Marshal(command{Action: act, ID: "client/1", Item: "BV0000000001:1"})
		if w := request(lan, "cmd", string(payload), k, nil); w.Code != 400 {
			t.Errorf("obsolete action %s accepted: %d", act, w.Code)
		}
	}
	st := probeMedia("BV0000000001:1")
	a := &agent{Queue: make(chan pending, 4)}
	st.EndID = "1"
	st.EndMedia = st.Media
	for _, native := range []bool{true, false} {
		st.NativeWatch = native
		h.pump(a, st)
		h.pump(a, st)
	}
	if len(a.Queue) > 0 {
		t.Fatal("desktop attempted autoplay")
	}
}
