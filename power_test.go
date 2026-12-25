package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExportAdjacent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "中文目录", "Extension")
	for i := 0; i < 2; i++ {
		p, err := exportAt(dir)
		if err != nil || p != dir {
			t.Fatal(err)
		}
	}
	if _, e := os.Stat(filepath.Join(dir, "manifest.json")); e != nil {
		t.Fatal(e)
	}
	other := t.TempDir()
	f := filepath.Join(other, "manifest.json")
	os.WriteFile(f, []byte(`{"name":"Other"}`), 0600)
	if _, e := exportAt(other); e == nil {
		t.Fatal("unrelated extension overwritten")
	}
}
func TestPowerFlow(t *testing.T) {
	for _, which := range []string{"now", "timeout", "cancel", "revoked", "offline", "transfer", "pc", "window", "normal"} {
		t.Run(which, func(t *testing.T) {
			h, lan := fixture()
			calls := make(chan struct{}, 3)
			h.ShutdownPC = func() error { calls <- struct{}{}; return nil }
			h.Countdown = func(*hub, string) {}
			key := paired(t, h, lan)
			for _, r := range []string{"power/prepare", "power/confirm", "allowShutdown", "cancelShutdown"} {
				if request(lan, r, "{}", key, nil).Code != 404 {
					t.Fatal("Web power route", r)
				}
			}
			d := device{App: true, ID: "app", Power: true}
			h.Home.Known = map[string]device{"a": d}
			h.Devices["app"] = d
			call := func(sig, op, body string, expected int) {
				t.Helper()
				w := httptest.NewRecorder()
				r := httptest.NewRequest("POST", "/power/"+op, strings.NewReader(body))
				h.powerRequest(w, r, sig)
				if w.Code != expected {
					t.Fatal(op, w.Code, w.Body.String())
				}
			}
			call("nobody", "prepare", `{"Delay":0}`, 403)
			call("a", "prepare", `{"Delay":15}`, 400)
			h.Streams = 1
			call("a", "prepare", `{"Delay":0}`, 409)
			h.Streams = 0
			delay := 30
			if which == "now" {
				delay = 0
			}
			call("a", "prepare", fmt.Sprintf(`{"Delay":%d}`, delay), 200)
			id := h.Power.ID
			body := fmt.Sprintf(`{"ID":"%s","Delay":%d}`, id, delay)
			if len(calls) > 0 {
				t.Fatal("executed before confirmation")
			}
			call("a", "confirm", fmt.Sprintf(`{"ID":"%s","Delay":%d}`, id, 30-delay), 409)
			if which == "timeout" {
				h.Power.Deadline = time.Now().Add(-time.Second)
				call("a", "confirm", body, 409)
				return
			}
			call("a", "confirm", body, 200)
			call("a", "confirm", body, 409)
			if delay == 30 {
				h.Lock()
				h.Power.Popup = which != "window"
				end := h.Power.Deadline
				if which != "offline" {
					h.Power.LastBeat = end.Add(-time.Second)
				}
				switch which {
				case "pc":
					h.cancelPowerLocked("PC")
				case "revoked":
					delete(h.Devices, "app")
				case "transfer":
					h.Streams = 1
				}
				h.Unlock()
				if which == "cancel" {
					call("a", "cancel", body, 200)
				}
				h.powerTick(id, end)
			}
			if which == "normal" || which == "now" {
				select {
				case <-calls:
				case <-time.After(time.Second):
					t.Fatal("expected shutdown")
				}
			} else {
				h.Lock()
				if h.Power.Phase != "cancelled" {
					t.Fatal(which, h.Power.Phase)
				}
				h.Unlock()
			}
			if len(calls) != 0 {
				t.Fatal("unexpected shutdown")
			}
		})
	}
}
