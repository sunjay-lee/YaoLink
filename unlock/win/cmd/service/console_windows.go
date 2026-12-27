package main

import (
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/lan"
)

var sessionInfo = windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")

func checkConsole(session uint32, c bridge.Config) bool { return consoleMatches(session, c, false) }
func consoleMatches(session uint32, c bridge.Config, desktop bool) bool {
	const infoEx = 25
	var info *bridge.ConsoleInfo
	var size uint32
	result, _, _ := sessionInfo.Call(0, uintptr(session), infoEx, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&size)))
	if result == 0 || info == nil {
		return false
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(info)))
	if uintptr(size) < unsafe.Sizeof(*info) {
		return false
	}
	if desktop {
		return bridge.ConsoleUnlocked(info.Level, info.Session, session, info.State, info.Flags, windows.UTF16ToString(info.User[:]), windows.UTF16ToString(info.Domain[:]), c)
	}
	return bridge.ConsoleReady(info.Level, info.Session, session, info.State, info.Flags, windows.UTF16ToString(info.User[:]), windows.UTF16ToString(info.Domain[:]), c)
}

func selectedNetwork(c bridge.Config, remote string) bool {
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && n.IP.String() == c.IP {
				current, ok := bridge.NewNetwork(n.IP, n.Mask, i.HardwareAddr)
				if ok && current.Network == c.Network && current.MAC == c.MAC && current.Broadcast == c.Broadcast {
					return lan.Direct(i.Index, c.IP, remote, c.Network)
				}
			}
		}
	}
	return false
}
