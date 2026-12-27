package lan

import "testing"

func TestWired(t *testing.T) {
	good := adapter{description: "Realtek PCIe GbE Family Controller", kind: 6, physical: 14,
		access: 2, oper: 1, admin: 1, link: 1, flags: 5, mac: []byte{2, 1, 2, 3, 4, 5}}
	tests := []struct {
		name   string
		adjust func(*adapter)
		want   bool
	}{
		{"realtek", func(a *adapter) {}, true},
		{"unspecified medium on hardware", func(a *adapter) { a.physical = 0 }, true},
		{"intel", func(a *adapter) { a.description = "Intel(R) Ethernet Controller I225-V" }, true},
		{"802.11", func(a *adapter) { a.kind = 71 }, false},
		{"wireless medium", func(a *adapter) { a.physical = 9 }, false},
		{"different link medium", func(a *adapter) { a.media = 16 }, false},
		{"tunnel", func(a *adapter) { a.tunnel = 1 }, false},
		{"loopback", func(a *adapter) { a.access = 1 }, false},
		{"one direction", func(a *adapter) { a.direction = 1 }, false},
		{"no hardware", func(a *adapter) { a.flags = 4 }, false},
		{"no connector", func(a *adapter) { a.flags = 1 }, false},
		{"filter", func(a *adapter) { a.flags |= 2 }, false},
		{"unauthenticated", func(a *adapter) { a.flags |= 8 }, false},
		{"media down", func(a *adapter) { a.flags |= 16 }, false},
		{"paused", func(a *adapter) { a.flags |= 32 }, false},
		{"suspended", func(a *adapter) { a.flags |= 64 }, false},
		{"endpoint", func(a *adapter) { a.flags |= 128 }, false},
		{"disabled", func(a *adapter) { a.admin = 2 }, false},
		{"offline", func(a *adapter) { a.oper = 2 }, false},
		{"unplugged", func(a *adapter) { a.link = 2 }, false},
		{"missing MAC", func(a *adapter) { a.mac = nil }, false},
		{"zero MAC", func(a *adapter) { a.mac = make([]byte, 6) }, false},
		{"multicast MAC", func(a *adapter) { a.mac = []byte{1, 1, 1, 1, 1, 1} }, false},
		{"virtual switch", func(a *adapter) { a.description = "Hyper-V Virtual Ethernet Adapter" }, false},
		{"legacy VPN", func(a *adapter) { a.physical = 0; a.description = "Mihomo" }, false},
		{"phone tether", func(a *adapter) { a.description = "Remote NDIS based Internet Sharing Device" }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := good
			tc.adjust(&a)
			if a.wired() != tc.want {
				t.Fatalf("got %v, expected %v", !tc.want, tc.want)
			}
		})
	}
}

func TestIndex(t *testing.T) {
	if validIndex(-1) || validIndex(0) || !validIndex(1) || !validIndex(32768) {
		t.Fatal("invalid interface selection")
	}
}
