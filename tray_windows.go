package main

import (
	"errors"
	"golang.org/x/sys/windows/registry"
	"os"
	"strings"
	"unicode/utf16"
	"unsafe"
)

const startupKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func startupCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	cmd := `"` + exe + `" --tray`
	if len(utf16.Encode([]rune(cmd))) >= 260 {
		return "", errors.New("程序路径过长，请移至较短的固定路径。")
	}
	return cmd, nil
}
func startupState() (bool, error) {
	cmd, err := startupCommand()
	if err != nil {
		return false, err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, startupKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer k.Close()
	old, _, err := k.GetStringValue("YaoLink")
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return strings.EqualFold(old, cmd), err
}
func setStartup(enable bool) error {
	cmd, err := startupCommand()
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, startupKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if enable {
		return k.SetStringValue("YaoLink", cmd)
	}
	current, _, err := k.GetStringValue("YaoLink")
	if err != nil {
		return err
	}
	if !strings.EqualFold(current, cmd) {
		return errors.New("启动项已更新，请重新打开菜单。")
	}
	return k.DeleteValue("YaoLink")
}
func confirmTray(hwnd uintptr, msg string) bool {
	return ui("MessageBoxW", hwnd, uintptr(unsafe.Pointer(str(msg))), uintptr(unsafe.Pointer(str("YaoLink · 局域网助手"))), promptFlags|0x00000124) == 6
}
func trayMenu(hwnd uintptr, h *hub) {
	menu := ui("CreatePopupMenu")
	if menu == 0 {
		return
	}
	defer ui("DestroyMenu", menu)
	add := func(flags, id uintptr, label string) {
		ui("AppendMenuW", menu, flags, id, uintptr(unsafe.Pointer(str(label))))
	}
	on, err := startupState()
	add(0, 1, "打开管理界面")
	add(0, 2, "打开接收目录")
	add(0x800, 0, "")
	var flag uintptr
	if on {
		flag = 8
	}
	add(flag, 3, "开机自启动（登录后）")
	add(0x800, 0, "")
	add(0, 4, "重启 YaoLink")
	add(0, 5, "退出 YaoLink")
	var pos [2]int32
	if ui("GetCursorPos", uintptr(unsafe.Pointer(&pos[0]))) == 0 {
		return
	}
	ui("SetForegroundWindow", hwnd)
	id := ui("TrackPopupMenu", menu, 0x100|0x80|2, uintptr(pos[0]), uintptr(pos[1]), 0, hwnd, 0)
	ui("PostMessageW", hwnd, 0, 0, 0)
	switch id {
	case 1:
		go open(home)
	case 2:
		h.Lock()
		dir := h.Exchange.dir
		h.Unlock()
		if p, e := cleanDir(dir); e == nil {
			go open(p)
		} else {
			alert("接收目录不可用，请检查保存路径。")
		}
	case 3:
		if err != nil {
			alert("无法读取启动设置：" + err.Error())
			return
		}
		if !on && !confirmTray(hwnd, "登录 Windows 后在托盘启动当前 YaoLink？仅当前用户生效，按连接设置恢复局域网。") {
			return
		}
		if e := setStartup(!on); e != nil {
			alert("自启动设置失败：" + e.Error())
		}
	case 4, 5:
		prompt := "退出 YaoLink？"
		if id == 4 {
			prompt = "重启 YaoLink？重启后将尝试重新监听原网卡。"
		}
		if !confirmTray(hwnd, prompt+"\nWeb 需重新配对，App 信任保留，队列及临时分享会清空。电脑原件与已保存文件保留。") {
			return
		}
		h.Lock()
		e := h.stopLocked(id == 4)
		h.Unlock()
		if e != nil {
			alert(e.Error())
		}
	}
}
