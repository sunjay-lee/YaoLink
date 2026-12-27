package desktop

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// No real network or OS power calls. The App router uses the same paired
// certificate fixture as TestSessionPowerBinding.
const schedule30 = `{"Action":"shutdown","Delay":30,"Schedule":true}`

func (f *sessionFixture) reserveShutdown(t *testing.T) (string, string) {
	t.Helper()
	info := f.call(t, "phone", "state", "{}", 200)["shutdown"].(map[string]any)
	if info["canSchedule"] != true || info["scheduled"] != false || info["canShutdown"] != true {
		t.Fatal("missing capability or unexpected job", info)
	}
	before := f.call(t, "phone", "power/prepare", schedule30, 200)
	if before["action"] != "shutdown" || before["scheduled"] != true || before["canSchedule"] != true ||
		before["phase"] != "prepared" || before["delay"] != float64(30) {
		t.Fatal("missing binding", before)
	}
	id := before["id"].(string)
	return id, fmt.Sprintf(`{"Action":"shutdown","Delay":30,"Schedule":true,"ID":%q}`, id)
}

func TestScheduledShutdownBinding(t *testing.T) {
	f := newSessionFixture(t)
	for _, bad := range []string{
		`{"Action":"shutdown","Delay":0,"Schedule":true}`, `{"Delay":30,"Schedule":true}`,
		`{"Action":"sleep","Delay":30,"Schedule":true}`, `{"Action":"lock","Delay":0,"Schedule":true}`,
		`{"Action":"shutdown","Delay":30,"Schedule":"true"}`, `{"Action":"shutdown","Delay":30,"Schedule":null}`,
		`{"Action":"shutdown","Delay":30,"Schedule":false,"schedule":true}`,
		`{"Action":"sleep","Action":"shutdown","Delay":30,"Schedule":true}`,
		`{"Action":"shutdown","Delay":30,"Scheduled":true}`, `{"Action":"shutdown","Delay":300,"Schedule":true}`,
	} {
		f.call(t, "phone", "power/prepare", bad, 400)
	}
	f.call(t, "unknown", "power/prepare", schedule30, 403)
	f.grant(t, "allowShutdown", false)
	f.call(t, "phone", "power/prepare", schedule30, 403)
	f.grant(t, "allowShutdown", true)
	id, confirm := f.reserveShutdown(t)
	legacy := fmt.Sprintf(`{"Action":"shutdown","Delay":30,"ID":%q}`, id)
	f.call(t, "phone", "power/confirm", legacy, 409)
	f.call(t, "other", "power/confirm", confirm, 409)
	f.call(t, "phone", "power/confirm", strings.Replace(confirm, "true", "false", 1), 409)
	f.call(t, "phone", "power/confirm", strings.Replace(confirm, `"Action":"shutdown",`, "", 1), 400)
	f.call(t, "phone", "power/cancel", legacy, 200)
	f.call(t, "phone", "power/confirm", confirm, 409)
	old := f.call(t, "phone", "power/prepare", `{"Delay":30}`, 200)
	if old["scheduled"] != false {
		t.Fatal("legacy job silently upgraded")
	}
	f.call(t, "phone", "power/confirm", strings.Replace(confirm, id, old["id"].(string), 1), 409)
	if len(f.invoked) != 0 || f.h.Power.Phase != "prepared" {
		t.Fatal("invalid command accepted")
	}
}

func TestScheduledShutdownTick(t *testing.T) {
	for _, mode := range []string{"offline", "rebind", "reconnectCancel", "otherDevice", "desktop", "window", "revoke", "removed", "changed", "transfer", "late", "quit", "manualStop"} {
		t.Run(mode, func(t *testing.T) {
			f := newSessionFixture(t)
			h := f.h
			id, confirm := f.reserveShutdown(t)
			job := f.call(t, "phone", "power/confirm", confirm, 200)
			if job["phase"] != "waiting" || job["scheduled"] != true || job["canSchedule"] != true || job["left"] != float64(30) {
				t.Fatal(job)
			}
			f.call(t, "phone", "power/confirm", confirm, 409)
			f.call(t, "other", "power/prepare", schedule30, 409)
			if mode != "window" {
				if _, visible := h.countdownUpdate(id, false); !visible {
					t.Fatal("no PC cancel window")
				}
			}
			h.Lock()
			end := h.Power.Deadline
			// Simulate no cached App connection, but retain its pairing.
			key, _ := h.byID("phone")
			h.revoke(key)
			h.Unlock()
			if mode == "rebind" || mode == "reconnectCancel" {
				h.Lock()
				saved := h.Current
				err := h.rebindLAN("", true)
				if mode == "reconnectCancel" {
					h.Current = saved
				}
				h.Unlock()
				if err != nil {
					t.Fatal(err)
				}
			}
			if mode != "window" && !h.powerTick(id, end.Add(-time.Second)) {
				t.Fatal("cancelled before deadline without phone heartbeat")
			}
			if len(f.invoked) != 0 {
				t.Fatal("early dispatch")
			}
			cancel := fmt.Sprintf(`{"Action":"shutdown","ID":%q}`, id)
			switch mode {
			case "reconnectCancel":
				resumed := f.call(t, "phone", "state", "{}", 200)["shutdown"].(map[string]any)
				if resumed["phase"] != "waiting" || resumed["id"] != id || resumed["scheduled"] != true {
					t.Fatal("lost countdown after reconnect", resumed)
				}
				f.call(t, "phone", "power/cancel", strings.Replace(cancel, id, "wrong", 1), 409)
				f.call(t, "phone", "power/cancel", cancel, 200)
				f.call(t, "phone", "power/cancel", cancel, 200)
			case "otherDevice":
				state := f.call(t, "other", "state", "{}", 200)["shutdown"].(map[string]any)
				if state["id"] != "" || state["scheduled"] != false {
					t.Fatal("leaked job to another device", state)
				}
				f.call(t, "other", "power/cancel", cancel, 409)
			case "desktop":
				h.countdownUpdate(id, true)
			case "revoke":
				f.grant(t, "allowShutdown", false)
			case "removed", "changed", "transfer", "quit", "manualStop":
				h.Lock()
				var err error
				switch mode {
				case "removed":
					err = h.forget("phone")
				case "changed":
					h.Home.Known[digest([]byte("phone"))] = device{App: true, Power: true, ID: "replacement"}
				case "transfer":
					h.Streams++
				case "quit":
					err = h.stopLocked(false)
				case "manualStop":
					err = h.startLAN("")
				}
				h.Unlock()
				if err != nil {
					t.Fatal(err)
				}
			case "late":
				end = end.Add(4 * time.Second)
			}
			if h.powerTick(id, end) || h.powerTick(id, end) {
				t.Fatal("countdown survived deadline")
			}
			if mode == "offline" || mode == "rebind" || mode == "otherDevice" {
				f.phase(t, "accepted")
				if len(f.invoked) != 1 || <-f.invoked != "shutdown" {
					t.Fatal("incorrect dispatch")
				}
				if mode != "rebind" {
					f.call(t, "phone", "power/cancel", cancel, 409)
				}
			} else {
				f.phase(t, "cancelled")
			}
			if len(f.invoked) != 0 {
				t.Fatal("unexpected shutdown")
			}
		})
	}
}

func TestScheduledShutdownAckFailure(t *testing.T) {
	for _, mode := range []string{"cancelled", "flush"} {
		t.Run(mode, func(t *testing.T) {
			f := newSessionFixture(t)
			_, body := f.reserveShutdown(t)
			r := httptest.NewRequest("POST", "/power/confirm", strings.NewReader(body))
			want := "error"
			if mode == "cancelled" {
				ctx, cancel := context.WithCancel(r.Context())
				cancel()
				r = r.WithContext(ctx)
				want = "cancelled"
			}
			f.h.powerRequest(failedPowerAck{httptest.NewRecorder()}, r, digest([]byte("phone")))
			f.phase(t, want)
			f.call(t, "phone", "power/confirm", body, 409)
			if len(f.invoked) != 0 {
				t.Fatal("disconnected confirmation executed")
			}
		})
	}
}

// Optional wall-clock run, using only fake OS callbacks and the in-process
// App HTTP router. No actual power action or external network connection.
func TestScheduledShutdownWallClock(t *testing.T) {
	if os.Getenv("YAOLINK_TIMER_REAL") != "1" {
		t.Skip("Set YAOLINK_TIMER_REAL=1 for a 31-second timer check")
	}
	offline, resumed, legacy := newSessionFixture(t), newSessionFixture(t), newSessionFixture(t)
	for _, f := range []*sessionFixture{offline, resumed, legacy} {
		f.h.Countdown = func(h *hub, id string) { h.countdownUpdate(id, false) }
	}
	_, confirm := offline.reserveShutdown(t)
	start := time.Now()
	offline.call(t, "phone", "power/confirm", confirm, 200)
	id, second := resumed.reserveShutdown(t)
	resumed.call(t, "phone", "power/confirm", second, 200)
	legacy.call(t, "phone", "state", "{}", 200)
	old := legacy.call(t, "phone", "power/prepare", `{"Delay":30}`, 200)
	legacy.call(t, "phone", "power/confirm", fmt.Sprintf(`{"Delay":30,"ID":%q}`, old["id"]), 200)
	time.Sleep(11 * time.Second)
	legacy.phase(t, "cancelled")
	state := resumed.call(t, "phone", "state", "{}", 200)["shutdown"].(map[string]any)
	t.Logf("reconnected after %.2fs, remaining %v", time.Since(start).Seconds(), state["left"])
	if state["id"] != id || state["phase"] != "waiting" || state["scheduled"] != true {
		t.Fatal("missing timer", state)
	}
	resumed.call(t, "phone", "power/cancel", fmt.Sprintf(`{"Action":"shutdown","ID":%q}`, id), 200)
	resumed.phase(t, "cancelled")
	select {
	case op := <-offline.invoked:
		elapsed := time.Since(start)
		if op != "shutdown" || elapsed < 30*time.Second || elapsed > 33*time.Second {
			t.Fatalf("unexpected %s %.2fs", op, elapsed.Seconds())
		}
		t.Logf("PC-only countdown delivered %s in %.2fs", op, elapsed.Seconds())
	case <-time.After(23 * time.Second):
		t.Fatal("missed deadline")
	}
	offline.phase(t, "accepted")
	time.Sleep(800 * time.Millisecond)
	if len(offline.invoked) != 0 || len(resumed.invoked) != 0 || len(legacy.invoked) != 0 {
		t.Fatal("unexpected dispatch")
	}
}
