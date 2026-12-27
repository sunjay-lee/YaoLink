package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"yaolink.local/unlock/internal/bridge"
)

var (
	powerInfo      = windows.NewLazySystemDLL("powrprof.dll").NewProc("CallNtPowerInformation")
	interruptTime  = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryInterruptTime")
	executionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")
)

// Use documented interrupt-time counts, not time-of-day or the mere
// closeness of two notifications. A failed observation disables deduplication.
func powerEvent(b *bridge.Broker, event uint32) {
	var cycle bridge.WakeCycle
	var now uint64
	if (event == bridge.PBTResumeAutomatic || event == bridge.PBTResumeSuspend) &&
		powerInfo.Find() == nil && interruptTime.Find() == nil {
		const lastWakeTime, lastSleepTime = 14, 15 // POWER_INFORMATION_LEVEL
		get := func(level uintptr, value *uint64) bool {
			status, _, _ := powerInfo.Call(level, 0, 0, uintptr(unsafe.Pointer(value)), unsafe.Sizeof(*value))
			return uint32(status) == 0 // STATUS_SUCCESS
		}
		if get(lastSleepTime, &cycle.Sleep) && get(lastWakeTime, &cycle.Wake) {
			cycle.Console = windows.WTSGetActiveConsoleSessionId()
			interruptTime.Call(uintptr(unsafe.Pointer(&now)))
		}
	}
	b.PowerEvent(event, cycle, now)
}

// Only after successful mobile authentication and local credential recovery.
// One display idle-timer reset; no persistent execution state, user input,
// screen dismissal or change to the normal Windows sign-in requirements.
func requestDisplay() {
	const displayRequired = 0x00000002 // ES_DISPLAY_REQUIRED
	if executionState.Find() == nil {
		executionState.Call(displayRequired)
	}
}
