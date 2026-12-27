package manager

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/lan"
	"yaolink.local/unlock/internal/system"
)

func RunOperation(action, ip string) {
	runtime.LockOSThread()
	if err := run(action, ip); err != nil {
		if errors.Is(err, errCancelled) {
			os.Exit(2)
		}
		windows.MessageBox(0, system.Ptr(err.Error()), system.Ptr("YaoLink · 电脑控制"), windows.MB_ICONERROR)
		os.Exit(1)
	}
}
func run(action, ip string) error {
	if !Bundled {
		return errors.New("当前构建不含登录组件，请使用完整安装包")
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("请在电脑控制中确认管理员权限")
	}
	h, err := windows.CreateMutex(nil, false, system.Ptr("Global\\YaoLink.Unlock.Setup.3.2"))
	if h != 0 {
		defer windows.CloseHandle(h)
	}
	if err == windows.ERROR_ALREADY_EXISTS {
		return errors.New("已有操作进行中，请先完成上一次确认")
	}
	if err != nil {
		return err
	}
	return operation(action, ip)
}

// Resolve the owner of the active desktop, not the administrator who may have
// approved the UAC prompt. This allows a separate standard test account.
func desktop() (c bridge.Config, err error) {
	var pid, session uint32
	if _, err = windows.GetWindowThreadProcessId(windows.GetShellWindow(), &pid); err != nil || pid == 0 {
		return c, errors.New("请在本机 Windows 桌面运行")
	}
	if windows.ProcessIdToSessionId(pid, &session) != nil || session == 0 || session != windows.WTSGetActiveConsoleSessionId() {
		return c, errors.New("请在本机操作，不支持远程桌面")
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return c, err
	}
	defer windows.CloseHandle(h)
	sid, err := system.ProcessUser(h)
	if err != nil {
		return c, err
	}
	c.Host, err = system.Host()
	if err != nil {
		return c, err
	}
	c.SID = sid.String()
	c.User, _, _, err = sid.LookupAccount("")
	if err != nil {
		return c, err
	}
	return c, system.Local(c)
}

type adapter struct {
	name   string
	config bridge.Config
}

func available() []adapter {
	var list []adapter
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagBroadcast == 0 {
			continue
		}
		description, ok := lan.WiredInfo(i.Index)
		if !ok {
			continue
		}
		if description == "" {
			description = i.Name
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			c, ok := bridge.NewNetwork(n.IP, n.Mask, i.HardwareAddr)
			if !ok {
				continue
			}
			list = append(list, adapter{c.IP + "    " + description, c})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
	return list
}
func snapshot() (v viewState) {
	c, err := desktop()
	v.Account = c.Host + "\\" + c.User
	networks := available()
	for _, n := range networks {
		v.Networks = append(v.Networks, n.name)
	}
	v.CanInstall = err == nil && len(networks) > 0
	if err != nil {
		v.Notice = err.Error()
	} else if len(networks) == 0 {
		v.Notice = "请接好网线，确认以太网已获得家庭局域网 IPv4 地址。"
	}
	dir, err := system.Root()
	if err != nil {
		v.CanInstall = false
		v.Notice = err.Error()
		return
	}
	if !owned(dir) {
		if _, e := os.Stat(dir); e == nil {
			v.CanInstall = false
			v.Notice = "安装目录已存在，无法确认归属。"
		}
		return
	}
	v.Installed = true
	installed := installedSet(dir, uiImages)
	v.Unknown = installed == unrecognized
	v.Patch = installed == previousV3
	v.Enabled = system.RegString(system.CP, "") == system.Label
	m, e := mgr.Connect()
	if e == nil {
		defer m.Disconnect()
		if s, err := ours(m, dir); err == nil {
			defer s.Close()
			v.serviceOwned = true
			if status, err := s.Query(); err == nil {
				v.Running = status.State == svc.Running
			}
		}
	}
	if v.Unknown {
		v.CanInstall = false
		v.Notice = "组件不完整或版本不匹配。请检查安装目录，卸载后重装。"
		return
	}
	current, err := system.Load(dir)
	if err != nil {
		v.CanInstall = false
		v.Notice = "配对数据不可用，请卸载组件后重装。"
		return
	}
	if !installed.matchesConfig(current.Version) {
		v.CanInstall = false
		v.Unknown = true
		v.Notice = "组件与配对数据版本不一致，请卸载组件后重装。"
		return
	}
	v.Upgrade = installed.canUpgrade(current.Version)
	if installed == previewOne {
		v.Legacy = "早期版本 1"
	} else if installed == previewTwo {
		v.Legacy = "早期版本 2"
	}
	v.stage = pairingStage(current)
	v.Account = current.Host + "\\" + current.User
	if c.SID != current.SID || !strings.EqualFold(c.User, current.User) || !strings.EqualFold(c.Host, current.Host) {
		v.CanInstall = false
		v.Notice = "请从原账户管理，或卸载后在新账户重新安装。"
		return
	}
	found := false
	for i, n := range networks {
		if n.config.IP == current.IP && n.config.MAC == current.MAC && n.config.Network == current.Network {
			v.Selected = i
			found = true
			break
		}
	}
	if !found {
		v.Notice = "原网卡或地址已改变，请选择当前网卡并重新配对。"
		if !current.Paired() {
			v.Notice = "有线网卡或地址已变化，请恢复原网络或卸载组件后重新安装。"
		}
	}
	if v.Upgrade {
		// Never display a legacy pairing code to the new app.
		return
	}
	if pairingStage(current) == "unknown" {
		v.Notice = "配对记录不完整，请卸载组件后重新安装。"
		return
	}
	v.Paired = current.Paired()
	if v.Paired {
		v.PhoneIP, v.PhoneCode = current.PhoneIP, phoneCode(current)
		if v.Enabled {
			v.LastApproval = system.RegString(system.Settings, "LastApproval")
		}
	}
	v.Rehearsed = current.Rehearsed && found && v.CanInstall
	code, pin := current.Code()
	v.Pin = pin
	if !found || !v.CanInstall {
		return
	}
	if code != "" {
		qr, e := qrcode.New(code, qrcode.Medium)
		if e != nil {
			v.Notice = "二维码生成失败，请检查账户名称。"
			return
		}
		v.QR = qr.Bitmap()
		v.Seconds = max(0, int(current.Expires-time.Now().Unix()))
	}
	return
}
func newConfig(index int, confirmedNetwork string) (bridge.Config, error) {
	user, err := desktop()
	if err != nil {
		return user, err
	}
	list := available()
	if index < 0 || index >= len(list) || list[index].name != confirmedNetwork {
		return user, errors.New("网卡不可用")
	}
	c := list[index].config
	c.Host = user.Host
	c.User = user.User
	c.SID = user.SID
	if err = c.NewIdentity(); err != nil {
		return c, err
	}
	if c.Version != configVersion || c.PhoneIP != "" {
		return c, errors.New("配对版本不匹配")
	}
	return c, nil
}
func change(action string, index int, confirmedNetwork string, approved viewState) error {
	dir, err := system.Root()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if action == "install" {
		c, e := newConfig(index, confirmedNetwork)
		if e != nil {
			return e
		}
		// The existing service requires a nonempty token even when no
		// invitation is active. Keep it expired until the user selects Pair.
		c.Expires = 0
		return install(m, dir, c)
	}
	if !owned(dir) {
		return errors.New("未找到本版本的安装记录，已停止操作")
	}
	if action == "uninstall" {
		return uninstall(m, dir)
	}
	s, err := ours(m, dir)
	if err != nil {
		return err
	}
	defer s.Close()
	if action == "disable" {
		return pause(s, dir)
	}
	c, err := system.Load(dir)
	if err != nil {
		return err
	}
	u, err := desktop()
	if err != nil {
		return err
	}
	if c.SID != u.SID || !strings.EqualFold(c.Host, u.Host) || !strings.EqualFold(c.User, u.User) {
		return errors.New("需要从最初配对的 Windows 账户操作")
	}
	if action != "upgrade" && c.Version != configVersion {
		return errors.New("配对数据版本不匹配，请检查已安装的组件")
	}
	switch action {
	case "pair":
		return issueInvitation(s, dir, c)
	case "update":
		return updateEngine(s, dir, c)
	case "renew", "upgrade":
		next, e := newConfig(index, confirmedNetwork)
		if e != nil {
			return e
		}
		if next.SID != c.SID {
			return errors.New("当前 Windows 账户已变化，请重新确认")
		}
		if action == "upgrade" {
			if e = upgradeReady(s, dir, c); e != nil {
				return e
			}
		} else if e = verifyInstalled(dir); e != nil {
			return e
		}
		if e = stop(s); e != nil {
			return e
		}
		if e = errors.Join(unregister(), removeCredential(dir)); e != nil {
			return e
		}
		if action == "upgrade" {
			if e = replaceService(dir); e != nil {
				return e
			}
		}
		if e = system.Save(dir, next); e != nil {
			return e
		}
		if e = allow(dir, next); e != nil {
			return e
		}
		if err = start(s); err != nil {
			return err
		}
		if action == "upgrade" {
			return describeEngine(s)
		}
		return nil
	case "enable":
		if !c.Paired() || !c.Rehearsed {
			return errors.New("请先在手机上完成配对和指纹验证")
		}
		if err = system.Local(c); err != nil {
			return err
		}
		if err = verifyInstalled(dir); err != nil {
			return err
		}
		if err = protectedPath(dir, true); err != nil {
			return err
		}
		if err = preflight(dir); err != nil {
			return err
		}
		if err = freeKeys(); err != nil {
			return err
		}
		// The service is still in rehearsal. A cancelled PC prompt must not
		// register anything, interrupt rehearsal or keep a stale credential.
		if err = enrollCredential(dir, c, approved); err != nil {
			if cleanupErr := removeCredential(dir); cleanupErr != nil {
				return fmt.Errorf("未能清除本机加密记录。%w", cleanupErr)
			}
			return err
		}
		if err = stop(s); err != nil {
			return errors.Join(err, removeCredential(dir))
		}
		if err = allow(dir, c); err == nil {
			err = register(dir, c)
		}
		if err == nil {
			err = start(s)
		}
		if err != nil {
			e := pause(s, dir)
			return errors.Join(fmt.Errorf("启用失败，请确认原登录方式可用。%w", err), e)
		}
		return nil
	}
	return errors.New("无效操作")
}

func owned(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, marker))
	return err == nil && string(data) == system.CLSID
}
