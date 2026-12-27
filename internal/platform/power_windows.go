package platform

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// LockWorkStation is asynchronous. A successful call only indicates
// that Windows initiated the request.
func LockPC() error {
	ok, _, err := user.NewProc("LockWorkStation").Call()
	if ok == 0 {
		return fmt.Errorf("LockWorkStation: %w", err)
	}
	return nil
}

// Ask for sleep explicitly. Keep wake events enabled, never force a
// transition, and do not substitute hibernation or shutdown on failure.
func SleepPC() (result error) {
	suspend := windows.NewLazySystemDLL("powrprof.dll").NewProc("SetSuspendState")
	if err := suspend.Find(); err != nil {
		return err
	}
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	var request, prev windows.Tokenprivileges
	request.PrivilegeCount = 1
	request.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if err := windows.LookupPrivilegeValue(nil, str("SeShutdownPrivilege"), &request.Privileges[0].Luid); err != nil {
		return err
	}
	// AdjustTokenPrivileges can return TRUE with ERROR_NOT_ALL_ASSIGNED.
	// Read GetLastError from the same call and restore the exact prior state.
	var size uint32
	adjust := windows.NewLazySystemDLL("advapi32.dll").NewProc("AdjustTokenPrivileges")
	ok, _, err := adjust.Call(uintptr(token), 0, uintptr(unsafe.Pointer(&request)), unsafe.Sizeof(prev),
		uintptr(unsafe.Pointer(&prev)), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return fmt.Errorf("AdjustTokenPrivileges: %w", err)
	}
	if prev.PrivilegeCount != 0 {
		defer func() {
			if e := windows.AdjustTokenPrivileges(token, false, &prev, 0, nil, nil); e != nil {
				result = errors.Join(result, e)
			}
		}()
	}
	if err != syscall.Errno(0) {
		return err
	}
	ok, _, err = suspend.Call(0, 0, 0)
	if byte(ok) == 0 { // BOOLEAN, not BOOL
		return fmt.Errorf("SetSuspendState: %w", err)
	}
	return nil
}

// The OS timeout is always zero. The optional cancellable wait is entirely in YaoLink.
func ShutdownPC() error {
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	cmd := exec.Command(filepath.Join(dir, "shutdown.exe"), "/s", "/t", "0")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
func ShowCountdown(update func(cancel bool) (seconds int, active bool)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const def = 0x80000000
	inst, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	win := ui("CreateWindowExW", 8, uintptr(unsafe.Pointer(str("STATIC"))), uintptr(unsafe.Pointer(str("YaoLink · 远程关机"))), 0x10c80000, def, def, 430, 170, 0, 0, inst, 0)
	if win == 0 {
		return
	}
	defer ui("DestroyWindow", win)
	label := ui("CreateWindowExW", 0, uintptr(unsafe.Pointer(str("STATIC"))), 0, 0x50000001, 10, 18, 390, 36, win, 0, inst, 0)
	button := ui("CreateWindowExW", 0, uintptr(unsafe.Pointer(str("BUTTON"))), uintptr(unsafe.Pointer(str("取消关机"))), 0x50010001, 94, 63, 222, 43, win, 1, inst, 0)
	if button == 0 || label == 0 {
		return
	}
	ui("ShowWindow", win, 5)
	raiseDialog(win, false)
	ui("UpdateWindow", win)
	ui("SetFocus", button)
	var msg struct {
		Hwnd    uintptr
		Code    uint32
		W, L    uintptr
		Time    uint32
		X, Y    int32
		Private uint32
	}

	last := -1
	for {
		cancel := false
		for ui("PeekMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1) != 0 {
			if (msg.Hwnd == button && msg.Code == 0x202) || msg.Code == 0x10 || msg.Code == 0x12 || (msg.Code == 0x100 && (msg.W == 13 || msg.W == 27 || msg.W == 32)) || (msg.Code == 0x112 && msg.W&0xfff0 == 0xf060) {
				cancel = true
				break
			}
			ui("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
			ui("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
		}
		left, active := update(cancel || ui("IsWindowVisible", win) == 0)
		if !active {
			return
		}
		if left != last {
			ui("SetWindowTextW", label, uintptr(unsafe.Pointer(str(fmt.Sprintf("已授权手机请求关机，剩余 %d 秒", left)))))
			last = left
		}
		time.Sleep(50 * time.Millisecond)
	}
}
