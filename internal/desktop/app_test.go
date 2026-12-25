package desktop

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTrayUsesCurrentInboxAndStopGate(t *testing.T) {
	h := newHub()
	tray := h.tray()
	if tray.HomeURL != home {
		t.Fatal("wrong management URL")
	}
	// The tray outlives individual settings changes.
	dir := t.TempDir()
	h.Exchange.dir = dir
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tray.Inbox(); err != nil || got != want {
		t.Fatalf("inbox = %q, %v, want %q", got, err, want)
	}
	h.Streams = 1
	if err := tray.Stop(true); err == nil || h.Stopping {
		t.Fatal("restart allowed during download")
	}
	h.Streams = 0
	if err := tray.Stop(true); err != nil || !h.Restart {
		t.Fatal("restart rejected after transfer", err)
	}
	select {
	case <-tray.Quit:
	default:
		t.Fatal("tray did not receive the stop signal")
	}
}

func TestCountdownFollowsCurrentRequest(t *testing.T) {
	h := newHub()
	h.Power = shutdownJob{ID: "current", Phase: "waiting", Deadline: time.Now().Add(30 * time.Second)}
	if _, live := h.countdownUpdate("old", true); live || h.Power.Popup || h.Power.Phase != "waiting" {
		t.Fatal("a previous window affected the current request")
	}
	if left, live := h.countdownUpdate("current", false); !live || !h.Power.Popup || left < 1 || left > 31 {
		t.Fatal("missing countdown", left)
	}
	if _, live := h.countdownUpdate("current", true); live || h.Power.Phase != "cancelled" {
		t.Fatal("desktop cancellation failed")
	}
	if _, live := h.countdownUpdate("current", false); live {
		t.Fatal("cancelled request revived")
	}
}
