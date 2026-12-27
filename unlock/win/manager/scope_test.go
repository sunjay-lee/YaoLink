package manager

import "testing"

func TestFirewallScope(t *testing.T) {
	const local, phone, network = "192.168.1.4", "192.168.1.9", "192.168.1.0/24"
	for _, tc := range []struct {
		addr   string
		paired bool
		want   string
	}{
		{"", false, network},
		{phone, true, phone},
		{phone, false, ""},
		{"", true, ""},
		{local, true, ""},
		{"192.168.1.0", true, ""},
		{"192.168.1.255", true, ""},
		{"192.168.2.4", true, ""},
		{"192.168.1.4,192.168.1.5", true, ""},
		{"::ffff:192.168.1.9", true, ""},
		{"any", true, ""},
	} {
		got, err := firewallScope(local, network, tc.addr, tc.paired)
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("addr %q paired %v: got %q, %v", tc.addr, tc.paired, got, err)
		}
	}
}
