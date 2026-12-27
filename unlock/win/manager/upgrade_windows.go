package manager

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/system"
)

const stagedService = system.Binary + ".new"

type imageStamp struct {
	size  int64
	mtime int64
	sum   [32]byte
}

// Only the UI polling loop uses this cache. Every mutating action requiring
// verified binaries hashes the on-disk files again without consulting it.
type imageCache map[string]imageStamp

var uiImages = make(imageCache)
var expectedImages = map[string][32]byte{
	system.Provider: sha256.Sum256(providerImage),
	smokeName:       sha256.Sum256(smokeImage),
	system.Binary:   sha256.Sum256(serviceImage),
}

func imageDigest(path string, cache imageCache) ([32]byte, error) {
	var empty [32]byte
	info, err := os.Lstat(path)
	if err != nil {
		return empty, err
	}
	attrs, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || !info.Mode().IsRegular() || attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 ||
		info.Size() < 1 || info.Size() > 64<<20 {
		return empty, errors.New("组件文件类型或长度异常")
	}
	stamp := imageStamp{size: info.Size(), mtime: info.ModTime().UnixNano()}
	if cached, found := cache[path]; found && cached.size == stamp.size && cached.mtime == stamp.mtime {
		return cached.sum, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return empty, err
	}
	defer f.Close()
	h := sha256.New()
	if n, err := io.Copy(h, io.LimitReader(f, stamp.size+1)); err != nil || n != stamp.size {
		return empty, errors.New("读取组件失败")
	}
	copy(stamp.sum[:], h.Sum(nil))
	if cache != nil {
		cache[path] = stamp
	}
	return stamp.sum, nil
}

func installedSet(dir string, cache imageCache) imageSet {
	return identifyImages(expectedImages, system.Binary, func(name string) ([32]byte, error) {
		return imageDigest(filepath.Join(dir, name), cache)
	})
}

// Both older previews create a protected directory owned by BUILTIN\Administrators
// with only inheritable full access for SYSTEM and Administrators. Check the
// actual ACL rather than relying on Unix mode bits, which Windows ignores.
func protectedPath(path string, root bool) error {
	deny := errors.New("组件的访问权限已改变，请检查安装目录")
	attr, err := windows.GetFileAttributes(system.Ptr(path))
	if err != nil || attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 ||
		(attr&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != root {
		return deny
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return deny
	}
	if root {
		owner, _, err := sd.Owner()
		if err != nil || owner == nil || !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
			return deny
		}
		control, _, err := sd.Control()
		if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
			return deny
		}
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 2 {
		return deny
	}
	var admin, localSystem bool
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace == nil ||
			ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 ||
			ace.Mask != 0x1f01ff {
			return deny
		} // FILE_ALL_ACCESS
		const inheritedByChildren = windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE
		if root && ace.Header.AceFlags&inheritedByChildren != inheritedByChildren {
			return deny
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		admin = admin || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid)
		localSystem = localSystem || sid.IsWellKnown(windows.WinLocalSystemSid)
	}
	if !admin || !localSystem {
		return deny
	}
	return nil
}

func upgradeReady(s *mgr.Service, dir string, c bridge.Config) error {
	return validateUpgrade(s, dir, c, false)
}
func validateUpgrade(s *mgr.Service, dir string, c bridge.Config, sameFormat bool) error {
	images := installedSet(dir, nil)
	valid := images.canUpgrade(c.Version)
	if sameFormat {
		valid = (images == previousV3 || images == currentSet) && c.Version == configVersion
	}
	if !owned(dir) || !valid {
		return errors.New("旧版程序与配对数据不匹配，未覆盖任何程序")
	}
	if err := protectedPath(dir, true); err != nil {
		return err
	}
	for _, name := range []string{marker, system.ConfigName, system.Binary, system.Provider, smokeName} {
		if err := protectedPath(filepath.Join(dir, name), false); err != nil {
			return err
		}
	}
	cfg, err := s.Config()
	if err != nil || (cfg.DisplayName != system.Label && cfg.DisplayName != EngineName) || cfg.ServiceType != windows.SERVICE_WIN32_OWN_PROCESS ||
		cfg.StartType != mgr.StartAutomatic || !strings.EqualFold(cfg.ServiceStartName, "LocalSystem") ||
		!strings.EqualFold(cfg.BinaryPathName, syscall.EscapeArg(filepath.Join(dir, system.Binary))) {
		return errors.New("旧版服务的账户、名称、类型或路径不匹配")
	}
	if err = system.Local(c); err != nil {
		return err
	}
	// Old records must not be interpreted as current device credentials.
	// Validate legacy registration against its original account directly.
	if freeKeys() != nil && !(system.RegString(system.CP, "") == system.Label &&
		system.RegString(system.COM, "") == system.Label &&
		strings.EqualFold(system.RegString(system.Class, ""), filepath.Join(dir, system.Provider)) &&
		system.RegString(system.Class, "ThreadingModel") == "Apartment" &&
		system.RegString(system.Settings, "UserSid") == c.SID &&
		system.RegString(system.Settings, "UserName") == c.User) {
		return errors.New("登录组件注册信息与当前配对不符")
	}
	return nil
}

// Only the service changed. Its staging file is exclusive and lives in the
// same protected directory, so replacement cannot fall back to copying.
func replaceService(dir string) error {
	dst := filepath.Join(dir, system.Binary)
	f, err := os.CreateTemp(dir, stagedService+"-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(serviceImage); err == nil {
		err = f.Sync()
	}
	if end := f.Close(); err == nil {
		err = end
	}
	if err != nil {
		return err
	}
	if err = protectedPath(tmp, false); err != nil {
		return err
	}
	digest, err := imageDigest(tmp, nil)
	if err != nil || digest != expectedImages[system.Binary] {
		return errors.New("新版服务写入校验失败")
	}
	// SCM can report Stopped slightly before the old image is unmapped.
	for attempt := 0; ; attempt++ {
		err = windows.MoveFileEx(system.Ptr(tmp), system.Ptr(dst), windows.MOVEFILE_WRITE_THROUGH|windows.MOVEFILE_REPLACE_EXISTING)
		if err == nil {
			break
		}
		if attempt >= 9 || (!errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED)) {
			return fmt.Errorf("无法替换旧版服务。%w", err)
		}
		time.Sleep(80 * time.Millisecond)
	}
	if err = protectedPath(dst, false); err != nil {
		return err
	}
	return verifyInstalled(dir)
}

// Cosmetic SCM text for the unelevated status page. It is NOT a trust signal.
// The elevated task always rechecks all image hashes, ACLs and registrations.
const EngineName = "YaoLink · 开机与解锁"
const EngineLabel = "YaoLink · 仅允许配对手机通过局域网登录。可在「电脑控制」中管理。"

func describeEngine(s *mgr.Service) error {
	const keep = windows.SERVICE_NO_CHANGE
	if err := windows.ChangeServiceConfig(s.Handle, keep, keep, keep, nil, nil, nil, nil, nil, nil, system.Ptr(EngineName)); err != nil {
		return err
	}
	d := windows.SERVICE_DESCRIPTION{Description: system.Ptr(EngineLabel)}
	return windows.ChangeServiceConfig2(s.Handle, windows.SERVICE_CONFIG_DESCRIPTION, (*byte)(unsafe.Pointer(&d)))
}

// Only the pinned v3 service can take this path. Never call pause, unregister,
// save, read the password envelope, regenerate keys or rewrite firewall rules.
func updateEngine(s *mgr.Service, dir string, c bridge.Config) error {
	if installedSet(dir, nil) == currentSet && c.Version == configVersion {
		if err := validateUpgrade(s, dir, c, true); err != nil {
			return err
		}
		st, e := s.Query()
		if e != nil {
			return e
		}
		if st.State == svc.Stopped {
			if e = start(s); e != nil {
				return e
			}
		} else if st.State != svc.Running {
			return errors.New("服务正在切换状态，请稍后重试")
		}
		return describeEngine(s)
	}
	if err := validateUpgrade(s, dir, c, true); err != nil {
		return err
	}
	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State != svc.Running && st.State != svc.Stopped {
		return errors.New("服务正在切换状态，请稍后重试")
	}
	if err = stop(s); err != nil {
		return err
	}
	// Stop before replacing the EXE and revalidate against the pinned images.
	// Service state written before shutdown remains the authority on restart.
	if err = validateUpgrade(s, dir, c, true); err != nil {
		return err
	}
	if err = replaceService(dir); err != nil {
		if st.State == svc.Running && installedSet(dir, nil) == previousV3 && validateUpgrade(s, dir, c, true) == nil {
			return errors.Join(err, start(s))
		}
		return err
	}
	if err = start(s); err != nil {
		return fmt.Errorf("服务已更新但启动失败。请用原方式登录，检查网卡和端口后点击「启动组件」，无需重新配对。%w", err)
	}
	return describeEngine(s)
}
