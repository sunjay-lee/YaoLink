package manager

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/system"
)

const smokeName = "ProviderSmoke.exe"

func components() map[string][]byte {
	return map[string][]byte{system.Provider: providerImage, system.Binary: serviceImage, smokeName: smokeImage}
}

// Test the exact protected DLL in a separate process before registering it.
// It cannot enumerate real users and never submits credentials.
func preflight(dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, smokeName))
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil || !bytes.HasPrefix(out, []byte("PASS: provider COM")) {
		return fmt.Errorf("登录组件预检未通过，未启用登录。%v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

const marker = "YaoLinkUnlock.id"
const firewallRule = "YaoLink Unlock 3.2 {2AA7A276-632C-485D-87CD-6FD94FFCB023}"

func verifyInstalled(dir string) error {
	if installedSet(dir, nil) != currentSet {
		return errors.New("组件与当前版本不一致，请卸载后重新安装")
	}
	return nil
}
func ours(m *mgr.Mgr, dir string) (*mgr.Service, error) {
	s, err := m.OpenService(system.Name)
	if err != nil {
		return nil, err
	}
	cfg, err := s.Config()
	if err != nil || !strings.EqualFold(cfg.BinaryPathName, syscall.EscapeArg(filepath.Join(dir, system.Binary))) {
		s.Close()
		return nil, errors.New("服务路径不匹配，未修改此服务")
	}
	return s, nil
}
func wait(s *mgr.Service, target svc.State) error {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		status, e := s.Query()
		if e != nil {
			return e
		}
		if status.State == target {
			return nil
		}
		if target == svc.Running && status.State == svc.Stopped {
			return fmt.Errorf("服务未能运行（%d / %d）。请检查账户及 TCP 端口 39829", status.Win32ExitCode, status.ServiceSpecificExitCode)
		}
		time.Sleep(120 * time.Millisecond)
	}
	return errors.New("等待服务状态变更超时")
}
func start(s *mgr.Service) error {
	if e := s.Start(); e != nil {
		return fmt.Errorf("启动服务失败。%w", e)
	}
	return wait(s, svc.Running)
}
func stop(s *mgr.Service) error {
	st, e := s.Query()
	if e != nil {
		return e
	}
	if st.State == svc.Stopped {
		return nil
	}
	if st.State != svc.StopPending {
		if _, e = s.Control(svc.Stop); e != nil && !errors.Is(e, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return e
		}
	}
	return wait(s, svc.Stopped)
}
func pause(s *mgr.Service, dir string) error {
	// First remove the provider from future enumeration. A current provider
	// cannot claim once the registration is gone, even before the SCM stop.
	err := errors.Join(unregister(), stop(s), removeCredential(dir))
	if err != nil {
		return err
	}
	images := installedSet(dir, nil)
	c, loadErr := system.Load(dir)
	if loadErr != nil || !images.matchesConfig(c.Version) {
		return errors.New("服务和手机登录已暂停。组件版本未知，请卸载后重装。")
	}
	if images != currentSet {
		return nil // Never restart a legacy service.
	}
	return start(s)
}
func netsh(args ...string) error {
	system32, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(system32, "netsh.exe"), append([]string{"advfirewall", "firewall"}, args...)...)
	cmd.Dir = system32
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}
func removeRule(dir string) error {
	return netsh("delete", "rule", "name="+firewallRule, "dir=in", "program="+filepath.Join(dir, system.Binary))
}
func allow(dir string, c bridge.Config) error {
	if c.Version != configVersion {
		return errors.New("配对版本不一致，未更改防火墙")
	}
	remote, err := firewallScope(c.IP, c.Network, c.PhoneIP, c.Paired())
	if err != nil {
		return err
	}
	// When narrowing to one phone, never leave a broader rule alongside it.
	if e := removeRule(dir); e != nil && netsh("show", "rule", "name="+firewallRule) == nil {
		return fmt.Errorf("原防火墙规则未能移除，未添加新规则。%w", e)
	}
	if e := netsh("add", "rule", "name="+firewallRule, "dir=in", "action=allow", "profile=private", "protocol=TCP", "localport="+bridge.Port, "localip="+c.IP, "remoteip="+remote, "program="+filepath.Join(dir, system.Binary), "enable=yes", "edge=no"); e != nil {
		return fmt.Errorf("无法建立专用网络防火墙规则。%w", e)
	}
	return nil
}
func set(path string, values map[string]string) error {
	k, already, e := registry.CreateKey(registry.LOCAL_MACHINE, path, registry.SET_VALUE|registry.QUERY_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if already {
		return errors.New("登录组件的注册位置已存在，为防止覆盖已停止")
	}
	for name, val := range values {
		if e := k.SetStringValue(name, val); e != nil {
			return e
		}
	}
	return nil
}
func freeKeys() error {
	for _, path := range []string{system.CP, system.COM, system.Settings} {
		k, e := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
		if e == nil {
			k.Close()
			return errors.New("已有同名登录组件，请先卸载原版本")
		}
		if !errors.Is(e, registry.ErrNotExist) && !errors.Is(e, windows.ERROR_PATH_NOT_FOUND) {
			return e
		}
	}
	return nil
}
func register(dir string, c bridge.Config) error {
	if e := freeKeys(); e != nil {
		return e
	}
	if e := set(system.Settings, map[string]string{"UserSid": c.SID, "UserName": c.User}); e != nil {
		return e
	}
	if e := set(system.COM, map[string]string{"": system.Label}); e != nil {
		return e
	}
	if e := set(system.Class, map[string]string{"": filepath.Join(dir, system.Provider), "ThreadingModel": "Apartment"}); e != nil {
		return e
	}
	return set(system.CP, map[string]string{"": system.Label})
}
func unregister() error {
	var problems []error
	for _, path := range []string{system.CP, system.Class, system.COM, system.Settings} {
		e := registry.DeleteKey(registry.LOCAL_MACHINE, path)
		if e != nil && !errors.Is(e, registry.ErrNotExist) && !errors.Is(e, windows.ERROR_PATH_NOT_FOUND) {
			problems = append(problems, e)
		}
	}
	return errors.Join(problems...)
}
func install(m *mgr.Mgr, dir string, c bridge.Config) (err error) {
	if e := freeKeys(); e != nil {
		return e
	}
	if s, e := m.OpenService(system.Name); e == nil {
		s.Close()
		return errors.New("存在同名服务，请先移除旧版本")
	} else if !errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return e
	}
	if err = system.CreateRoot(dir); err != nil {
		return fmt.Errorf("无法创建受保护的全新目录。%w", err)
	}
	if err = os.WriteFile(filepath.Join(dir, marker), []byte(system.CLSID), 0600); err != nil {
		os.Remove(dir)
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, uninstall(m, dir))
		}
	}()
	for name, data := range components() {
		if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return err
		}
	}
	if err = verifyInstalled(dir); err != nil {
		return err
	}
	if err = system.Save(dir, c); err != nil {
		return err
	}
	s, err := m.CreateService(system.Name, filepath.Join(dir, system.Binary), mgr.Config{
		DisplayName: EngineName, Description: EngineLabel,
		ErrorControl: mgr.ErrorNormal, StartType: mgr.StartAutomatic, Dependencies: []string{"Tcpip", "SamSs"},
	})
	if err != nil {
		return err
	}
	defer s.Close()
	if err = allow(dir, c); err != nil {
		return err
	}
	return start(s)
}
func uninstall(m *mgr.Mgr, dir string) error {
	if !owned(dir) {
		return errors.New("未找到本版本安装记录")
	}
	var problems []error
	if e := unregister(); e != nil {
		problems = append(problems, e)
	}
	s, e := ours(m, dir)
	if e == nil {
		if e = stop(s); e == nil {
			e = s.Delete()
		}
		s.Close()
	}
	if e != nil && !errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) && !errors.Is(e, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		problems = append(problems, e)
	}
	if e = removeCredential(dir); e != nil {
		problems = append(problems, e)
	}
	if e = removeRule(dir); e != nil {
		// A missing matching rule also gives exit code 1. In that case there is
		// nothing left to remove. Retain an error for a rule that still exists.
		if netsh("show", "rule", "name="+firewallRule) == nil {
			problems = append(problems, fmt.Errorf("防火墙规则移除失败。%w", e))
		}
	}
	for _, file := range []string{system.ConfigName, system.ConfigName + ".new", stagedService, smokeName, system.Provider, system.Binary} {
		path := filepath.Join(dir, file)
		for n := 0; n < 10; n++ {
			e = os.Remove(path)
			if e == nil || os.IsNotExist(e) {
				break
			}
			time.Sleep(80 * time.Millisecond)
		}
		if e != nil && !os.IsNotExist(e) {
			problems = append(problems, fmt.Errorf("请重启后再点一次卸载。%w", e))
		}
	}
	if e = errors.Join(problems...); e != nil {
		return e
	}
	if e = os.Remove(filepath.Join(dir, marker)); e != nil {
		return e
	}
	return os.Remove(dir)
}
