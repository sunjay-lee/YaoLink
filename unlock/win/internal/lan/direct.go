package lan

import (
	"encoding/binary"
	"net/netip"
)

type link struct {
	local, remote netip.Addr
	network       netip.Prefix
}

// ValidHost checks a unicast address against a canonical, wholly RFC1918
// IPv4 network. Use this for setup choices as well as socket endpoints.
func ValidHost(a netip.Addr, p netip.Prefix) bool {
	if !p.IsValid() || !p.Addr().Is4() || p != p.Masked() || !p.Addr().IsPrivate() ||
		p.Bits() > 30 || !p.Contains(a) || a == p.Addr() {
		return false
	}
	end := p.Addr().As4()
	binary.BigEndian.PutUint32(end[:], binary.BigEndian.Uint32(end[:])|(^uint32(0)>>p.Bits()))
	bcast := netip.AddrFrom4(end)
	return bcast.IsPrivate() && a != bcast
}

func parseLink(local, remote, network string) (link, bool) {
	p, err := netip.ParsePrefix(network)
	if err != nil {
		return link{}, false
	}
	a, err := netip.ParseAddr(local)
	if err != nil || !ValidHost(a, p) {
		return link{}, false
	}
	b, err := netip.ParseAddr(remote)
	if err != nil || !ValidHost(b, p) || a == b {
		return link{}, false
	}
	return link{a, b, p}, true
}

type route struct {
	index       uint32
	luid        uint64
	source, via netip.Addr
	destination netip.Prefix
}

func (l link) matches(r route, index uint32, luid uint64) bool {
	return r.index == index && r.luid == luid && r.source == l.local &&
		r.via == netip.IPv4Unspecified() && r.destination == l.network
}
