package manager

import (
	"errors"
	"net/netip"

	"yaolink.local/unlock/internal/lan"
)

// Before pairing, invite the configured LAN. After pairing, never fall back
// to a subnet rule if the bound phone address is missing or invalid.
func firewallScope(local, network, phone string, paired bool) (string, error) {
	ip, e := netip.ParseAddr(local)
	subnet, err := netip.ParsePrefix(network)
	if e != nil || err != nil || !lan.ValidHost(ip, subnet) {
		return "", errors.New("本机有线网络地址无效，请重新配对")
	}
	if phone == "" && !paired {
		return subnet.String(), nil
	}
	remote, err := netip.ParseAddr(phone)
	if !paired || err != nil || !lan.ValidHost(remote, subnet) || remote == ip {
		return "", errors.New("手机地址无效，请重新配对")
	}
	return remote.String(), nil
}
