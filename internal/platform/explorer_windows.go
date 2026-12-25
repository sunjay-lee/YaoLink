package platform

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	folderOpens          folderRequests
	shellWindowsClass, _ = windows.GUIDFromString("{9BA05972-F6A8-11CF-A442-00A0C90A8F39}")
	shellWindowsIID, _   = windows.GUIDFromString("{85CB6900-4D95-11CF-960C-0080C7F4EE85}")
	topBrowserSID, _     = windows.GUIDFromString("{4C96BE40-915C-11CF-99D3-00AA004AE837}")
	shellBrowserIID, _   = windows.GUIDFromString("{000214E2-0000-0000-C000-000000000046}")
	queryService         = windows.NewLazySystemDLL("shlwapi.dll").NewProc("IUnknown_QueryService")
	initBuffer           = windows.NewLazySystemDLL("propsys.dll").NewProc("InitVariantFromBuffer")
)

// VARIANT has an 8-byte header and space for two pointers in its union.
type shellVariant struct {
	header [4]uint16
	data   [2]uintptr
}
type shellObject struct{ vtable *[16]uintptr }

func (obj *shellObject) release() {
	syscall.SyscallN(obj.vtable[2], uintptr(unsafe.Pointer(obj))) // IUnknown::Release
}

func openFolder(path string, id uint64) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != windows.Errno(1) {
		shellOpen(path)
		return
	}
	defer windows.CoUninitialize()
	if !shellOpen(path) {
		return
	}
	deadline := time.Now().Add(2 * time.Second)
	if queryService.Find() != nil || initBuffer.Find() != nil {
		return
	}
	// Marshal the absolute shell item ID list as VT_ARRAY | VT_UI1.
	// Matching just a caption or the newest Explorer window is ambiguous.
	var pidl unsafe.Pointer
	hr, _, _ := shell.NewProc("SHParseDisplayName").Call(uintptr(unsafe.Pointer(str(path))), 0, uintptr(unsafe.Pointer(&pidl)), 0, 0)
	if hr != 0 || pidl == nil {
		return
	}
	defer windows.CoTaskMemFree(pidl)
	size, _, _ := shell.NewProc("ILGetSize").Call(uintptr(pidl))
	var location shellVariant
	hr, _, _ = initBuffer.Call(uintptr(pidl), size, uintptr(unsafe.Pointer(&location)))
	if hr != 0 {
		return
	}
	defer windows.NewLazySystemDLL("oleaut32.dll").NewProc("VariantClear").Call(uintptr(unsafe.Pointer(&location)))

	var collection *shellObject
	const localServer = 4 // CLSCTX_LOCAL_SERVER
	hr, _, _ = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance").Call(
		uintptr(unsafe.Pointer(&shellWindowsClass)), 0, localServer, uintptr(unsafe.Pointer(&shellWindowsIID)), uintptr(unsafe.Pointer(&collection)))
	if hr != 0 || collection == nil {
		return
	}
	defer collection.release()
	folderOpens.focusOnce(id, deadline, func() uintptr { return collection.findFolder(&location) }, raiseExplorer)
}

func (collection *shellObject) findFolder(location *shellVariant) uintptr {
	var empty shellVariant
	var hwnd int32 // FindWindowSW returns a LONG even on Win64
	var dispatch *shellObject
	const explorer, needDispatch = 0, 1                 // SWC_EXPLORER, SWFO_NEEDDISPATCH
	hr, _, _ := syscall.SyscallN(collection.vtable[15], // IShellWindows::FindWindowSW
		uintptr(unsafe.Pointer(collection)), uintptr(unsafe.Pointer(location)), uintptr(unsafe.Pointer(&empty)),
		explorer, uintptr(unsafe.Pointer(&hwnd)), needDispatch, uintptr(unsafe.Pointer(&dispatch)))
	if hr != 0 || dispatch == nil {
		return 0
	}
	defer dispatch.release()

	// On Windows 11 several tabs can share a frame. Require the matching
	// tab's visible shell view in that very frame before raising it.
	var browser, view *shellObject
	hr, _, _ = queryService.Call(uintptr(unsafe.Pointer(dispatch)), uintptr(unsafe.Pointer(&topBrowserSID)),
		uintptr(unsafe.Pointer(&shellBrowserIID)), uintptr(unsafe.Pointer(&browser)))
	if hr != 0 || browser == nil {
		return 0
	}
	defer browser.release()
	hr, _, _ = syscall.SyscallN(browser.vtable[15], uintptr(unsafe.Pointer(browser)), uintptr(unsafe.Pointer(&view))) // QueryActiveShellView
	if hr != 0 || view == nil {
		return 0
	}
	defer view.release()
	var child uintptr
	hr, _, _ = syscall.SyscallN(view.vtable[3], uintptr(unsafe.Pointer(view)), uintptr(unsafe.Pointer(&child))) // IOleWindow::GetWindow
	root := uintptr(uint32(hwnd))
	if hr != 0 || root == 0 || child == 0 || ui("IsWindowVisible", child) == 0 || ui("GetAncestor", child, 2) != root {
		return 0
	}
	return root
}

func raiseExplorer(hwnd uintptr) {
	var class [64]uint16
	if _, err := windows.GetClassName(windows.HWND(hwnd), &class[0], int32(len(class))); err != nil {
		return
	}
	switch windows.UTF16ToString(class[:]) {
	case "CabinetWClass", "ExploreWClass":
	default:
		return
	}
	if ui("IsIconic", hwnd) != 0 {
		ui("ShowWindowAsync", hwnd, 9) // SW_RESTORE
	} else if ui("GetForegroundWindow") == hwnd {
		return
	}
	if ui("SetForegroundWindow", hwnd) == 0 {
		// Windows can deny foreground activation. Request normal HWND_TOP
		// once, without forcing focus or granting permanent topmost status.
		const flags = 0x4000 | 0x10 | 0x2 | 0x1 // ASYNCWINDOWPOS | NOACTIVATE | NOMOVE | NOSIZE
		ui("SetWindowPos", hwnd, 0, 0, 0, 0, 0, flags)
	}
}
