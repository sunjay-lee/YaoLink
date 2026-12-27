package lan

import (
	"strings"

	"golang.org/x/sys/windows"
)

// Wired reports whether the Windows interface index currently denotes a
// connected hardware Ethernet adapter suitable for generating a wake profile.
func Wired(index int) bool {
	_, ok := WiredInfo(index)
	return ok
}

// WiredInfo returns the driver's adapter description for display. Re-query
// the current index when creating a profile; indexes can change after reboot.
func WiredInfo(index int) (description string, ok bool) {
	description, _, ok = wiredInfo(index)
	return description, ok
}

func wiredInfo(index int) (string, uint64, bool) {
	if !validIndex(index) {
		return "", 0, false
	}
	r := windows.MibIfRow2{InterfaceIndex: uint32(index)}
	if windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &r) != nil ||
		r.InterfaceIndex != uint32(index) || r.InterfaceLuid == 0 || r.PhysicalAddressLength != 6 {
		return "", 0, false
	}
	a := adapter{
		description: strings.TrimSpace(windows.UTF16ToString(r.Description[:])),
		kind:        r.Type, tunnel: r.TunnelType, media: r.MediaType, physical: r.PhysicalMediumType,
		access: r.AccessType, direction: r.DirectionType, flags: r.InterfaceAndOperStatusFlags,
		oper: r.OperStatus, admin: r.AdminStatus, link: r.MediaConnectState,
		mac: r.PhysicalAddress[:r.PhysicalAddressLength],
	}
	if !a.wired() {
		return "", 0, false
	}
	return a.description, r.InterfaceLuid, true
}
