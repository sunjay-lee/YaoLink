package manager

import "testing"

func TestControlStates(t *testing.T) {
	v := viewState{Networks: []string{"192.168.1.40    Ethernet"}, CanInstall: true}
	check := func(allowed ...string) {
		t.Helper()
		for _, op := range []string{"install", "pair", "enable", "disable", "update", "renew", "uninstall", "unlock", "submit", ""} {
			want := false
			for _, a := range allowed {
				want = want || a == op
			}
			if taskAllowed(op, v) != want {
				t.Fatalf("incorrect task %q for %v", op, v)
			}
		}
	}
	check("install")
	v.Installed = true
	v.Running = true
	check("update", "renew", "pair", "uninstall")
	v.Paired = true
	check("update", "renew", "pair", "uninstall")
	v.Rehearsed = true
	check("update", "renew", "pair", "enable", "uninstall")
	v.Enabled = true
	check("update", "renew", "disable", "uninstall")
	v.Patch = true
	check("update", "disable", "uninstall")
	v.Patch = false
	v.Upgrade = true
	check("renew", "disable", "uninstall")
	v.Upgrade = false
	v.Unknown = true
	check("disable", "uninstall")
}
func TestProtectedOperationIdentity(t *testing.T) {
	v := viewState{Account: "PC/user", Pin: "abc", Networks: []string{"10.9.2.11    Ethernet", "10.9.2.1    Ethernet"}, Paired: true, PhoneIP: "10.9.2.41"}
	if selectNetwork(v, "10.9.2.1") != 1 || selectNetwork(v, "10.9.2.10") != -1 || selectNetwork(v, "") != -1 {
		t.Fatal("unmatched interface")
	}
	before := v
	before.Seconds = 2
	if !sameTarget(v, before) {
		t.Fatal("countdown alone")
	}
	for _, alter := range []func(*viewState){
		func(x *viewState) { x.Notice = "network unavailable" }, func(x *viewState) { x.serviceOwned = !x.serviceOwned },
		func(x *viewState) { x.Pin = "q" }, func(x *viewState) { x.Account = "PC/other" },
		func(x *viewState) { x.PhoneIP = "10.9.2.42" }, func(x *viewState) { x.Enabled = true },
		func(x *viewState) { x.Patch = true }, func(x *viewState) { x.Networks = []string{"10.9.2.1    Other"} },
	} {
		after := v
		alter(&after)
		if sameTarget(v, after) {
			t.Fatal("stale action")
		}
	}
	v.Networks = append(v.Networks, v.Networks[1])
	if selectNetwork(v, "10.9.2.1") != -1 {
		t.Fatal("duplicate interface")
	}
}
