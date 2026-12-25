package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// The OS timeout is always zero. The optional cancellable wait is entirely in YaoLink.
func shutdownPC() error {
	dir, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	cmd := exec.Command(filepath.Join(dir, "shutdown.exe"), "/s", "/t", "0")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
func countdownWindow(h *hub, id string) {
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
		h.Lock()
		if h.Power.ID != id || h.Power.Phase != "waiting" {
			h.Unlock()
			return
		}
		if cancel || ui("IsWindowVisible", win) == 0 {
			h.cancelPowerLocked("电脑已取消关机")
			h.Unlock()
			return
		}
		h.Power.Popup = true
		left := int(time.Until(h.Power.Deadline).Seconds()) + 1
		h.Unlock()
		if left != last {
			ui("SetWindowTextW", label, uintptr(unsafe.Pointer(str(fmt.Sprintf("已授权手机请求关机，剩余 %d 秒", left)))))
			last = left
		}
		time.Sleep(50 * time.Millisecond)
	}
}
