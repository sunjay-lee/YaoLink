package manager

import (
	"errors"
	"slices"
	"strings"
)

var errCancelled = errors.New("已取消操作")

func sameTarget(a, b viewState) bool {
	return a.Notice == b.Notice && a.serviceOwned == b.serviceOwned &&
		a.Account == b.Account && a.Pin == b.Pin && a.PhoneIP == b.PhoneIP && a.PhoneCode == b.PhoneCode && a.Upgrade == b.Upgrade && a.Patch == b.Patch && a.Legacy == b.Legacy && a.Unknown == b.Unknown && a.Installed == b.Installed && a.Paired == b.Paired && a.Rehearsed == b.Rehearsed && a.Enabled == b.Enabled && a.Running == b.Running && a.CanInstall == b.CanInstall && slices.Equal(a.Networks, b.Networks)
}
func taskAllowed(action string, v viewState) bool {
	current := v.Installed && !v.Upgrade && !v.Unknown && !v.Patch
	switch action {
	case "install":
		return !v.Installed && v.CanInstall && len(v.Networks) > 0
	case "renew":
		return (current || v.Upgrade) && v.CanInstall && len(v.Networks) > 0
	case "pair":
		return current && v.Running && !v.Enabled && v.CanInstall && v.Notice == ""
	case "enable":
		return current && v.Running && v.Paired && v.Rehearsed && !v.Enabled && v.CanInstall && v.Notice == ""
	case "update":
		return v.Installed && !v.Unknown && !v.Upgrade
	case "disable":
		return v.Installed && v.Enabled
	case "uninstall":
		return v.Installed
	}
	return false
}
func selectNetwork(v viewState, ip string) int {
	if ip == "" {
		return -1
	}
	choice := -1
	for i, network := range v.Networks {
		if strings.HasPrefix(network, ip+"    ") {
			if choice != -1 {
				return -1
			}
			choice = i
		}
	}
	return choice
}
