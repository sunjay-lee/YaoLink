package platform

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var user = windows.NewLazySystemDLL("user32.dll")
var shell = windows.NewLazySystemDLL("shell32.dll")

//go:uintptrescapes
func ui(name string, args ...uintptr) uintptr { v, _, _ := user.NewProc(name).Call(args...); return v }
func str(v string) *uint16                    { s, _ := windows.UTF16PtrFromString(v); return s }

// Only short-lived native dialogs go topmost. Never change a browser's z-order.
const promptFlags = 0x00040000 | 0x00010000 // MB_TOPMOST | MB_SETFOREGROUND
func raiseDialog(hwnd uintptr, activate bool) {
	if hwnd == 0 {
		return
	}
	flags := uintptr(0x0001 | 0x0002) // SWP_NOSIZE | SWP_NOMOVE
	if !activate {
		flags |= 0x0010
	} // SWP_NOACTIVATE
	ui("SetWindowPos", hwnd, ^uintptr(0), 0, 0, 0, 0, flags)
	if activate {
		ui("SetForegroundWindow", hwnd)
	}
}
func Alert(msg string) {
	ui("MessageBoxW", 0, uintptr(unsafe.Pointer(str(msg))), uintptr(unsafe.Pointer(str("YaoLink · 局域网助手"))), promptFlags|0x40)
}
func Open(path string) {
	if filepath.IsAbs(path) {
		go openFolder(path, folderOpens.latest.Add(1))
		return
	}
	shellOpen(path)
}

func shellOpen(path string) bool {
	if windows.ShellExecute(0, str("open"), str(path), nil, nil, 1) != nil {
		Alert("请手动打开 " + path)
		return false
	}
	return true
}

// Limit the non-printing shortcut to a normal foreground Edge or Chrome window.
func ActivateFullscreen() error {
	denied := errors.New("请先在电脑上点一下 Edge 或 Chrome 中的视频，再试全屏")
	hwnd := ui("GetForegroundWindow")
	var class [128]uint16
	ui("GetClassNameW", hwnd, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	if hwnd == 0 || windows.UTF16ToString(class[:]) != "Chrome_WidgetWin_1" {
		return denied
	}
	var pid uint32
	ui("GetWindowThreadProcessId", hwnd, uintptr(unsafe.Pointer(&pid)))
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return denied
	}
	defer windows.CloseHandle(proc)
	var path [1024]uint16
	size := uint32(len(path))
	if windows.QueryFullProcessImageName(proc, 0, &path[0], &size) != nil {
		return denied
	}
	switch strings.ToLower(filepath.Base(windows.UTF16ToString(path[:size]))) {
	case "msedge.exe", "chrome.exe":
	default:
		return denied
	}
	for _, vk := range []uintptr{0x10, 0x11, 0x12, 0x5b, 0x5c} {
		if ui("GetAsyncKeyState", vk)&0x8000 != 0 {
			return errors.New("请松开电脑上的组合键后重试")
		}
	}
	if hwnd != ui("GetForegroundWindow") {
		return denied
	}
	return Press(0x87) // VK_F24
}

// KEYBDINPUT inside the x64 INPUT union.
func Press(key byte) error {
	type input struct {
		Kind, Pad             uint32
		VK, Scan              uint16
		Flags, Time, Reserved uint32
		Extra, Fill           uintptr
	}
	flags := uint32(1)
	if key == 0x87 {
		flags = 0
	}
	events := [2]input{{Kind: 1, VK: uint16(key), Flags: flags}, {Kind: 1, VK: uint16(key), Flags: flags | 2}}
	if ui("SendInput", 2, uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(input{})) != 2 {
		return errors.New("系统未接收按键，请检查浏览器和YaoLink的运行权限")
	}
	return nil
}

type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	Extra, ExtraWin                    int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}
type notifyData struct {
	Size               uint32
	Window             uintptr
	ID, Flags, Message uint32
	Icon               uintptr
	Tip                [128]uint16
	State, Mask        uint32
	Info               [256]uint16
	Version            uint32
	Title              [64]uint16
	InfoFlags          uint32
	Guid               [16]byte
	Balloon            uintptr
}

func RunTray(trayConfig Tray) {
	q := trayConfig.Quit
	menuOpen := false
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const event = 0x8001
	var tray notifyData
	notify := shell.NewProc("Shell_NotifyIconW")
	add := func() { notify.Call(0, uintptr(unsafe.Pointer(&tray))) }
	taskbar := ui("RegisterWindowMessageW", uintptr(unsafe.Pointer(str("TaskbarCreated"))))
	cb := windows.NewCallback(func(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case event:
			if l == 0x202 {
				go Open(trayConfig.HomeURL)
			}
			if (l == 0x205 || l == 0x7B) && !menuOpen {
				menuOpen = true
				trayMenu(hwnd, trayConfig)
				menuOpen = false
			}
			return 0
		case uint32(taskbar):
			if tray.Window != 0 {
				add()
			}
			return 0
		case 0x10:
			_ = trayConfig.Stop(false)
			return 0
		case 0x8002:
			ui("EndMenu")
			ui("PostQuitMessage", 0)
			return 0
		}
		return ui("DefWindowProcW", hwnd, uintptr(msg), w, l)
	})
	inst, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	cls := windowClass{Proc: cb, Name: str("YaoLinkTray"), Instance: inst}
	cls.Size = uint32(unsafe.Sizeof(cls))
	if ui("RegisterClassExW", uintptr(unsafe.Pointer(&cls))) == 0 {
		<-q
		return
	}
	hwnd := ui("CreateWindowExW", 0, uintptr(unsafe.Pointer(cls.Name)), 0, 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		<-q
		return
	}
	tray = notifyData{Window: hwnd, ID: 1, Flags: 7, Message: event, Icon: ui("LoadIconW", inst, 1)}
	if tray.Icon == 0 {
		tray.Icon = ui("LoadIconW", 0, 32512)
	}
	tray.Size = uint32(unsafe.Sizeof(tray))
	tip, _ := windows.UTF16FromString("YaoLink · 左键打开管理页，右键显示菜单")
	copy(tray.Tip[:], tip)
	add()
	go func() { <-q; ui("PostMessageW", hwnd, 0x8002, 0, 0) }()
	var msg struct {
		Hwnd    uintptr
		Code    uint32
		W, L    uintptr
		Time    uint32
		X, Y    int32
		Private uint32
	}
	for {
		ret := ui("GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if ret == 0 || int32(ret) == -1 || msg.Code == 0x8002 {
			break
		}
		ui("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		ui("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
	notify.Call(2, uintptr(unsafe.Pointer(&tray)))
	ui("DestroyWindow", hwnd)
}
