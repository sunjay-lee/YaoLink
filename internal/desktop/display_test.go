package desktop

import (
	"encoding/json"
	"testing"
	"time"

	"yaolink.local/desktop/internal/platform"
)

func TestDisplayRequiresGrantedMatchingApp(t *testing.T) {
	f := newSessionFixture(t)
	var pulses int
	f.h.DisplayPC = func() bool { pulses++; return true }
	body := func(host, ip string) string {
		data, _ := json.Marshal(map[string]string{"Host": host, "IP": ip})
		return string(data)
	}
	const path = "power/display"
	name, ip := platform.DisplayHost(), f.h.Current.IP
	if name == "" {
		t.Fatal("missing display host")
	}
	target := body(name, ip)
	check := func(peer, payload string, expected int) {
		t.Helper()
		w := f.serve(peer, path, payload)
		if w.Code != expected {
			t.Fatalf("display %q want %d got %d", peer, expected, w.Code)
		}
	}
	web := paired(t, f.h, f.web)
	if w := request(f.web, path, target, web, nil); w.Code != 404 {
		t.Fatal("web path", w.Code)
	}
	check("untrusted", target, 403)
	check("phone", target, 403) // only shutdown, no Session
	f.grant(t, "allowSession", true)
	check("phone", body(name+"-other", ip), 403)
	check("phone", body(name, "192.168.1.24"), 403)
	check("phone", target+"{}", 400)
	check("phone", `{"Action":"shutdown","Delay":0}`, 400)
	f.h.Stopping = true
	check("phone", target, 403)
	f.h.Stopping = false
	f.h.Power = shutdownJob{ID: "test", Action: "shutdown", Phase: "waiting"}
	check("phone", target, 429)
	if pulses != 0 || f.h.Power.ID != "test" || f.h.Power.Phase != "waiting" {
		t.Fatal("unexpected side effects")
	}
	f.h.Power = shutdownJob{}
	f.call(t, "phone", "state", "{}", 200)
	f.call(t, "phone", "state", "{}", 200)
	if pulses != 0 {
		t.Fatal("polling triggered display")
	}
	check("phone", target, 204)
	check("phone", target, 429)
	check("other", target, 429)
	if pulses != 1 {
		t.Fatal("rate limit", pulses)
	}
	f.h.DisplayAt = f.h.DisplayAt.Add(-11 * time.Second)
	f.grant(t, "allowSession", false)
	check("phone", target, 403)
	f.grant(t, "allowSession", true)
	check("phone", target, 204)
	if pulses != 2 || f.h.Power.ID != "" || len(f.invoked) != 0 {
		t.Fatal("bad dispatch", pulses)
	}
}
