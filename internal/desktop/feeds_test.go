package desktop

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeAndFeedPermissions(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	t.Setenv("AppData", d)
	path := configPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"Advanced":true,"Favorites":true,"Queue":false,"LaterDelete":true,"Covers":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	h, lan := fixture()
	h.loadOptions()
	f := h.Options
	if !f.Favorites || f.Covers || f.LaterDelete || !f.Popular || !f.Ranking || f.History || f.Resume {
		t.Fatal("migration", f)
	}
	owner := paired(t, h, lan)
	check := func(action, item string, page, expected int) {
		t.Helper()
		b, _ := json.Marshal(command{ID: "demo/2", Action: action, Value: float64(page), Item: item})
		w := request(lan, "cmd", string(b), owner, nil)
		if w.Code != expected {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
	}
	check("history", "", 1, 403)
	check("resumeItem", "BV0000000001:2", 0, 403)
	check("ranking", "arbitrary", 1, 400)
	check("popular", "", 0, 400)
	f.Popular = false
	f.History = true
	h.apply(f)
	check("popular", "", 1, 403)
	check("ranking", "3", 1, 409)
	check("history", "not-a-cursor", 2, 400)
	check("restartItem", "BV0000000001:2", 0, 403)
	f.Ranking = false
	f.Resume = true
	h.apply(f)
	check("ranking", "0", 1, 403)
	check("position", "", 50, 400)
	f.Advanced = false
	h.apply(f)
	check("history", "", 1, 403)
}

func TestHistoryPosition(t *testing.T) {
	h, lan := fixture()
	owner := paired(t, h, lan)
	h.Options.History = true
	h.Options.Resume = true
	const key = "BV0000000001:3"
	s := h.shelf("browser/4")
	a := &agent{Queue: make(chan pending, 3)}
	p := pending{Owner: owner, Cmd: command{ID: "4", Action: "history"}}
	h.result("browser", p, "", json.RawMessage(`{"rows":[{"key":"BV0000000001:3","title":"测试","seconds":100,"progress":39}]}`))
	st := state{ID: "browser/4", LibraryCap: true, Media: "BV0000000001:1", Ready: true, Paused: true}
	for _, action := range []string{"resumeItem", "restartItem"} {
		p.Cmd = command{ID: "4", Item: key, Origin: "history", Action: action, Value: 99}
		done, feature, origin := h.localCommand(httptest.NewRecorder(), &p.Cmd, owner, s, st)
		if done || origin != "history" || p.Cmd.Action != "jump" {
			t.Fatal("no jump")
		}
		p.Feature, p.Origin = feature, origin
		h.result("browser", p, "", json.RawMessage(`{"opened":"BV0000000001:3","full":true}`))
		h.pump(a, st)
		if len(a.Queue) != 0 {
			t.Fatal("positioned on wrong part")
		}
		target := st
		target.Media = key
		h.pump(a, target)
		if len(a.Queue) != 1 {
			t.Fatal("expected positioning")
		}
		cmd := <-a.Queue
		if cmd.Cmd.Action != "position" || cmd.Cmd.Source != key || action == "resumeItem" && cmd.Cmd.Value != 39 || action == "restartItem" && cmd.Cmd.Value != 0 {
			t.Fatal(cmd.Cmd)
		}
		h.pump(a, target)
		if len(a.Queue) != 1 || (<-a.Queue).Cmd.Action != "play" {
			t.Fatal("must play after positioning")
		}
		target.Paused = false
		target.Full = true
		h.pump(a, target)
		h.Options.Resume = false
		if h.permitted(cmd) {
			t.Fatal("late positioning after revocation")
		}
		h.Options.Resume = true
	}
	f := h.Options
	f.History = false
	h.apply(f)
	if s.Follow != nil || len(s.Known) > 0 || h.permitted(p) {
		t.Fatal("history retained")
	}
}
