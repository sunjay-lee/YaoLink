// Package lan checks the active PC Ethernet adapter and local IPv4 return path.
// Detecting an adapter does not establish its power-state or firmware wake support.
package lan

import "strings"

// Values from netioapi.h, ifdef.h, ipifcons.h and ntddndis.h.
const (
	ethernet            = 6 // IF_TYPE_ETHERNET_CSMACD
	media8023           = 0
	physical8023        = 14
	physicalUnspecified = 0
	broadcast           = 2
	sendReceive         = 0
	up                  = 1
	connected           = 1
	hardware            = 1 << 0
	connector           = 1 << 2
)

type adapter struct {
	description                                      string
	kind, tunnel, media, physical, access, direction uint32
	oper, admin, link                                uint32
	flags                                            byte
	mac                                              []byte
}

func validIndex(index int) bool {
	return index > 0 && uint64(index) < 0xffffffff
}

func (a adapter) wired() bool {
	if a.kind != ethernet || a.tunnel != 0 || a.media != media8023 ||
		a.access != broadcast || a.direction != sendReceive ||
		a.oper != up || a.admin != up || a.link != connected {
		return false
	}
	// In MIB_IF_ROW2 we require hardware and a physical connector. All
	// other bits (filter, unauthenticated, disconnected, paused, low power,
	// endpoint) must be clear. Some older Ethernet drivers omit the physical
	// medium, so accept Unspecified only with all the other checks intact.
	if a.flags != hardware|connector ||
		(a.physical != physical8023 && a.physical != physicalUnspecified) {
		return false
	}
	if len(a.mac) != 6 || a.mac[0]&1 != 0 || [6]byte(a.mac) == [6]byte{} {
		return false
	}
	// Reject known synthetic interfaces even if the driver emulates
	// Ethernet hardware. A user-renamable interface alias is not evidence.
	desc := strings.ToLower(a.description)
	for _, token := range []string{"virtual", "虚拟", "虛擬", "vethernet", "hyper-v", "vmware",
		"wireguard", "wintun", "tap-windows", "mihomo", "tailscale", "zerotier", "vpn",
		"wi-fi", "wireless", "bluetooth", "rndis", "remote ndis"} {
		if strings.Contains(desc, token) {
			return false
		}
	}
	return true
}
