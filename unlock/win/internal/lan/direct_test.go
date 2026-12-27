package lan

import (
	"net/netip"
	"testing"
)

func TestParseLink(t *testing.T) {
	const pc, phone, subnet = "192.168.1.20", "192.168.1.21", "192.168.1.0/24"
	for _, tc := range []struct {
		name, a, b, cidr string
		want             bool
	}{
		{"home", pc, phone, subnet, true},
		{"wide subnet", "10.0.0.255", "10.0.1.0", "10.0.0.0/8", true},
		{"small subnet", "172.31.255.253", "172.31.255.254", "172.31.255.252/30", true},
		{"same address", pc, pc, subnet, false},
		{"local network", "192.168.1.0", phone, subnet, false},
		{"remote network", pc, "192.168.1.0", subnet, false},
		{"local broadcast", "192.168.1.255", phone, subnet, false},
		{"remote broadcast", pc, "192.168.1.255", subnet, false},
		{"different local subnet", "192.168.0.2", phone, subnet, false},
		{"different remote subnet", pc, "192.168.2.5", subnet, false},
		{"includes public range", "10.0.0.1", "10.0.1.1", "10.0.0.0/7", false},
		{"public", "203.0.113.10", "203.0.113.11", "203.0.113.0/24", false},
		{"link local", "169.254.0.1", "169.254.0.2", "169.254.0.0/16", false},
		{"point to point", pc, phone, "192.168.1.20/31", false},
		{"noncanonical", pc, phone, "192.168.1.8/24", false},
		{"ipv6", "fd00::1", "fd00::2", "fd00::/64", false},
		{"mapped", pc, "::ffff:192.168.1.21", subnet, false},
		{"malformed CIDR", pc, phone, "192.168.1.0", false},
		{"endpoint with port", pc, phone + ":8080", subnet, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, got := parseLink(tc.a, tc.b, tc.cidr); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRoute(t *testing.T) {
	l, ok := parseLink("192.168.1.20", "192.168.1.21", "192.168.1.0/24")
	if !ok {
		t.Fatal("invalid test link")
	}
	r := route{index: 4, luid: 123, source: l.local, via: netip.IPv4Unspecified(), destination: l.network}
	if !l.matches(r, 4, 123) || l.matches(r, 5, 123) || l.matches(r, 4, 456) {
		t.Fatal("interface comparison")
	}
	for _, alter := range []func(*route){
		func(r *route) { r.via = netip.MustParseAddr("192.168.1.1") },
		func(r *route) { r.via = netip.Addr{} },
		func(r *route) { r.source = netip.MustParseAddr("192.168.1.19") },
		func(r *route) { r.destination = netip.MustParsePrefix("192.168.1.0/25") },
		func(r *route) { r.destination = netip.MustParsePrefix("192.168.1.21/32") },
	} {
		bad := r
		alter(&bad)
		if l.matches(bad, 4, 123) {
			t.Fatalf("unexpected route accepted: %+v", bad)
		}
	}
}
