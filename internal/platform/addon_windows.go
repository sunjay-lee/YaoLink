package platform

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"yaolink.local/unlock/manager"
)

var taskBusy atomic.Bool

func RunLoginTask(op, ip string) {
	if !ValidTask(op, ip) {
		os.Exit(1)
	}
	manager.RunOperation(op, ip)
}

// The child is always this EXE. Its only output to the normal desktop process
// is its exit code. It has no HTTP listener and accepts no further instructions.
type shellExecution struct {
	Size, Flags                       uint32
	Owner                             windows.HWND
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance                          windows.Handle
	Item                              uintptr
	Class                             *uint16
	ClassKey                          windows.Handle
	HotKey                            uint32
	Icon, Process                     windows.Handle
}

func RequestLoginTask(op, ip string) error {
	if !manager.Bundled || !ValidTask(op, ip) {
		return errors.New("当前操作不可用")
	}
	if !taskBusy.CompareAndSwap(false, true) {
		return errors.New("请先完成当前 Windows 操作")
	}
	defer taskBusy.Store(false)
	exe, err := os.Executable()
	if err != nil || !filepath.IsAbs(exe) {
		return errors.New("无法读取 YaoLink 路径")
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	args := ManagerFlag + " " + op
	if ip != "" {
		args += " " + ip
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != windows.Errno(1) {
		return errors.New("Windows 暂时无法确认此操作")
	}
	defer windows.CoUninitialize()
	se := shellExecution{Flags: 0x40 | 0x100 | 0x400, Verb: str("runas"), File: str(exe), Parameters: str(args), Directory: str(dir), Show: 1}
	se.Size = uint32(unsafe.Sizeof(se))
	rc, _, code := shell.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&se)))
	runtime.KeepAlive(se)
	if rc == 0 {
		if errors.Is(code, windows.ERROR_CANCELLED) {
			return errors.New("已取消 Windows 授权")
		}
		return errors.New("Windows 无法启动所选操作，请检查应用路径和权限")
	}
	if se.Process == 0 {
		return errors.New("无法确认操作结果，请查看当前状态")
	}
	defer windows.CloseHandle(se.Process)
	if r, e := windows.WaitForSingleObject(se.Process, windows.INFINITE); e != nil || r != windows.WAIT_OBJECT_0 {
		return errors.New("操作结果未知，请刷新")
	}
	var result uint32
	if windows.GetExitCodeProcess(se.Process, &result) == nil {
		if result == 0 {
			return nil
		}
		if result == 2 {
			return errors.New("已取消操作")
		}
	}
	return errors.New("没有完成操作，请检查 Windows 提示和当前状态")
}

func UnlockState() (v LoginState) {
	v.Pairing = "unknown"
	if !manager.Bundled {
		v.State = "unavailable"
		return
	}
	v.Networks = manager.WiredChoices()
	v.State = "unknown"
	scm, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if e != nil {
		return
	}
	defer windows.CloseServiceHandle(scm)
	h, e := windows.OpenService(scm, str("YaoLinkUnlock"), windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		v.State = "absent"
		v.Pairing = "unpaired"
		return
	}
	if e != nil {
		return
	}
	s := mgr.Service{Handle: h, Name: "YaoLinkUnlock"}
	defer s.Close()
	cfg, e := s.Config()
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	dir := filepath.Join(base, "YaoLinkUnlock")
	if e != nil || err != nil || !strings.EqualFold(cfg.BinaryPathName, syscall.EscapeArg(filepath.Join(dir, "YaoLinkService.exe"))) {
		return
	}
	status, e := s.Query()
	if e != nil {
		return
	}
	v.NeedsUpdate = cfg.Description != manager.EngineLabel
	v.Enabled, v.LastApproval = manager.LoginDisplay(dir)
	v.Pairing = manager.PairingDisplay(v.Enabled)
	switch status.State {
	case svc.Running:
		v.State = "running"
	case svc.Stopped:
		v.State = "stopped"
	default:
		v.State = "changing"
	}
	return
}
