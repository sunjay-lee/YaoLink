package platform

import (
	"os"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

func DiskFree(path string) (uint64, error) {
	var bytes uint64
	err := windows.GetDiskFreeSpaceEx(str(path), &bytes, nil, nil)
	return bytes, err
}
func MoveExclusive(a, b string) error { return windows.MoveFile(str(a), str(b)) }
func IsLink(path string, info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	attrs, e := windows.GetFileAttributes(str(path))
	return e != nil || attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

var folderDialog = windows.NewCallback(func(hwnd uintptr, msg uint32, param, data uintptr) uintptr {
	if msg == 1 { // BFFM_INITIALIZED
		raiseDialog(hwnd, true)
	}
	return 0
})

func PickDir() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); e != nil && e != windows.Errno(1) {
		return ""
	}
	defer windows.CoUninitialize()
	type browseInfo struct {
		Owner, Root     uintptr
		Display, Title  *uint16
		Flags           uint32
		Callback, Param uintptr
		Image           int32
	}
	var name, path [260]uint16
	b := browseInfo{Callback: folderDialog, Display: &name[0], Title: str("YaoLink · 选择手机文件的保存目录"), Flags: 0x51}
	pidl, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&b)))
	if pidl == 0 {
		return ""
	}
	defer windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree").Call(pidl)
	ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(pidl, uintptr(unsafe.Pointer(&path[0])))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(path[:])
}

var dropLock sync.Mutex
var dropped []string
var dropProc = windows.NewCallback(func(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case 0x233:
		query := shell.NewProc("DragQueryFileW")
		count, _, _ := query.Call(w, 0xffffffff, 0, 0)
		if count > 128 {
			Alert("一次最多 128 个项目")
		} else {
			for i := uintptr(0); i < count; i++ {
				n, _, _ := query.Call(w, i, 0, 0)
				if n == 0 || n > 32767 {
					continue
				}
				buf := make([]uint16, n+1)
				got, _, _ := query.Call(w, i, uintptr(unsafe.Pointer(&buf[0])), n+1)
				if got == n {
					dropped = append(dropped, windows.UTF16ToString(buf))
				}
			}
		}
		shell.NewProc("DragFinish").Call(w)
		ui("DestroyWindow", hwnd)
		return 0
	case 0xf:
		var ps [128]byte
		dc := ui("BeginPaint", hwnd, uintptr(unsafe.Pointer(&ps[0])))
		var rect [4]int32
		ui("GetClientRect", hwnd, uintptr(unsafe.Pointer(&rect[0])))
		ui("DrawTextW", dc, uintptr(unsafe.Pointer(str("将文件或文件夹拖到这里发送（可多选）"))), 0xffffffff, uintptr(unsafe.Pointer(&rect[0])), 0x25)
		ui("EndPaint", hwnd, uintptr(unsafe.Pointer(&ps[0])))
		return 0
	case 2:
		ui("PostQuitMessage", 0)
		return 0
	}
	return ui("DefWindowProcW", hwnd, uintptr(msg), w, l)
})

func DropPaths(peer string) []string {
	if !dropLock.TryLock() {
		return nil
	}
	defer dropLock.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dropped = nil
	inst, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	cls := windowClass{Proc: dropProc, Name: str("YaoLinkDrop"), Instance: inst, Background: 6, Cursor: ui("LoadCursorW", 0, 32512)}
	cls.Size = uint32(unsafe.Sizeof(cls))
	ui("RegisterClassExW", uintptr(unsafe.Pointer(&cls)))
	hwnd := ui("CreateWindowExW", 0x18, uintptr(unsafe.Pointer(cls.Name)), uintptr(unsafe.Pointer(str("YaoLink · 直传至 "+peer))), 0x00c80000, 0x80000000, 0, 560, 220, 0, 0, inst, 0)
	if hwnd == 0 {
		return nil
	}
	ui("ShowWindow", hwnd, 5)
	raiseDialog(hwnd, true)
	ui("UpdateWindow", hwnd)
	var msg struct {
		H       uintptr
		Msg     uint32
		W, L    uintptr
		Time    uint32
		X, Y    int32
		Private uint32
	}
	for {
		ret := ui("GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		ui("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		ui("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
	result := dropped
	dropped = nil
	return result
}
