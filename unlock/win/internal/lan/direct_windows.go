package lan

import (
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getBestRoute2 = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetBestRoute2")

// Direct rechecks the active Ethernet interface, addresses and IPv4 return
// route for a connection. Supply bare IPs from the actual socket endpoints
// and the configured network CIDR. Do not trust forwarded headers. This
// checks the PC's view of the link, not the peer's identity or proximity.
func Direct(index int, local, remote, network string) bool {
	l, ok := parseLink(local, remote, network)
	if !ok {
		return false
	}
	_, luid, ok := wiredInfo(index)
	if !ok {
		return false
	}

	// A scoped route lookup on its own could hide a better VPN route.
	var best uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: l.remote.As4()}, &best) != nil ||
		best != uint32(index) || !l.validAddresses(best, luid) || !l.excludeGateways(best) {
		return false
	}

	if getBestRoute2.Find() != nil {
		return false
	}
	var destination, source windows.RawSockaddrInet
	dest := (*windows.RawSockaddrInet4)(unsafe.Pointer(&destination))
	dest.Family, dest.Addr = windows.AF_INET, l.remote.As4()
	var row windows.MibIpForwardRow2
	// Leave SourceAddress null so Windows must independently choose the
	// expected source. AddressSortOptions is reserved and must be zero.
	rc, _, _ := getBestRoute2.Call(0, uintptr(best), 0, uintptr(unsafe.Pointer(&destination)),
		0, uintptr(unsafe.Pointer(&row)), uintptr(unsafe.Pointer(&source)))
	if rc != 0 {
		return false
	}
	p := row.DestinationPrefix
	return l.matches(route{
		index: row.InterfaceIndex, luid: row.InterfaceLuid,
		source: ipv4(&source), via: ipv4(&row.NextHop),
		destination: netip.PrefixFrom(ipv4(&p.Prefix), int(p.PrefixLength)),
	}, best, luid)
}

// SOCKADDR_INET contains a SOCKADDR_IN at offset zero for AF_INET.
func ipv4(sa *windows.RawSockaddrInet) netip.Addr {
	if sa.Family != windows.AF_INET {
		return netip.Addr{}
	}
	return netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(sa)).Addr)
}

func (l link) validAddresses(index uint32, luid uint64) bool {
	var table *windows.MibUnicastIpAddressTable
	if windows.GetUnicastIpAddressTable(windows.AF_INET, &table) != nil || table == nil {
		return false
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	found := false
	for _, row := range unsafe.Slice(&table.Table[0], table.NumEntries) {
		// x/sys exposes this SOCKADDR_INET union as RawSockaddrInet6.
		addr := ipv4((*windows.RawSockaddrInet)(unsafe.Pointer(&row.Address)))
		if addr == l.remote {
			return false // Reject all addresses on this PC, including aliases.
		}
		if addr == l.local && row.InterfaceIndex == index && row.InterfaceLuid == luid &&
			int(row.OnLinkPrefixLength) == l.network.Bits() &&
			row.DadState == windows.IpDadStatePreferred && row.SkipAsSource == 0 {
			found = true
		}
	}
	return found
}

func (l link) excludeGateways(index uint32) bool {
	var table *windows.MibIpForwardTable2
	if windows.GetIpForwardTable2(windows.AF_INET, &table) != nil || table == nil {
		return false
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	// Include secondary and destination-specific gateways on this LAN.
	for _, row := range table.Rows() {
		if row.InterfaceIndex == index && ipv4(&row.NextHop) == l.remote {
			return false
		}
	}
	return table.NumEntries != 0
}
