package platform

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Use the same name as the Windows login component (GetComputerName).
func DisplayHost() string {
	var name [256]uint16
	n := uint32(len(name))
	if windows.GetComputerName(&name[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(name[:])
}

func DisplayPC() bool {
	var process uint32
	if windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &process) != nil ||
		process != windows.WTSGetActiveConsoleSessionId() {
		return false
	}
	const infoEx = 25 // WTSSessionInfoEx
	query := windows.NewLazySystemDLL("wtsapi32.dll").NewProc("WTSQuerySessionInformationW")
	display := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")
	if query.Find() != nil || display.Find() != nil {
		return false
	}
	var header *displaySession
	var size uint32
	ok, _, _ := query.Call(0, uintptr(process), infoEx, uintptr(unsafe.Pointer(&header)), uintptr(unsafe.Pointer(&size)))
	if ok == 0 || header == nil {
		return false
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(header)))
	if uintptr(size) < unsafe.Sizeof(*header) || !header.open(process, windows.WTSGetActiveConsoleSessionId()) {
		return false
	}
	// One display idle-timer reset only. Never simulate input, keep a
	// display awake persistently or attempt to dismiss a lock screen.
	const displayRequired = 0x00000002 // ES_DISPLAY_REQUIRED
	previous, _, _ := display.Call(displayRequired)
	return previous != 0
}
