package manager

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/system"
)

type credUI struct {
	Size             uint32
	Parent           windows.HWND
	Message, Caption *uint16
	Banner           uintptr
}

func phoneCode(c bridge.Config) string {
	id := sha256.Sum256(c.PhoneKey)
	return base64.RawURLEncoding.EncodeToString(id[:])[:12]
}

// Use the fixed-name native credential dialog only after local opt-in.
// Do not let CredUI persist a second copy in Windows Credential Manager.
func enrollCredential(dir string, c bridge.Config, approved viewState) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	expected := c.Host + "\\" + c.User
	code := phoneCode(c)
	if !taskAllowed("enable", approved) || expected != approved.Account || c.PhoneIP != approved.PhoneIP || code != approved.PhoneCode {
		return errors.New("手机或账户已变化，请重新确认")
	}
	// Confirmation and local credential entry share one protected native
	// dialog. Show the device, consequences and account before submission.
	message := "手机  " + c.PhoneIP + "    校验码  " + code +
		"\n校验码一致后，输入本地 Windows 密码（非 PIN）。" +
		"\n仅该手机验证后可登录。密码由两端密钥加密，手机不接收密码。登录时本机短暂还原密码，若被控制可能泄露。" +
		"\n请保留原登录方式，改密码前先关闭指纹登录。"
	info := credUI{Caption: system.Ptr("YaoLink · 允许指纹登录"), Message: system.Ptr(message)}
	info.Size = uint32(unsafe.Sizeof(info))
	var name [514]uint16
	utf, err := windows.UTF16FromString(expected)
	if err != nil || len(utf) > len(name) {
		return errors.New("账户名无效")
	}
	copy(name[:], utf)
	var pwd [257]uint16
	defer clear(pwd[:])
	var save uint32
	const flags = 0x2 | 0x80 | 0x40000 | 0x100000 // no persistence, always show, generic, keep username
	prompt := windows.NewLazySystemDLL("credui.dll").NewProc("CredUIPromptForCredentialsW")
	result, _, _ := prompt.Call(uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(system.Ptr("YaoLink Unlock"))), 0, 0,
		uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)), uintptr(unsafe.Pointer(&pwd[0])), uintptr(len(pwd)), uintptr(unsafe.Pointer(&save)), flags)
	runtime.KeepAlive(info)
	if result == uintptr(windows.ERROR_CANCELLED) {
		return errCancelled
	}
	if result != 0 {
		return fmt.Errorf("本机凭据窗口无法使用（%d）", result)
	}
	if err = checkTarget(approved); err != nil {
		return err
	}
	if !strings.EqualFold(expected, windows.UTF16ToString(name[:])) {
		return errors.New("账户不匹配")
	}
	n := 0
	for n < len(pwd) && pwd[n] != 0 {
		n++
	}
	if n == 0 || n >= len(pwd) {
		return errors.New("仅支持非空本地密码，最多 256 个 UTF-16 单元")
	}
	// Single interactive validation for the signed-in account. No retries,
	// impersonation, network logon or retention of the resulting token.
	var tok windows.Token
	check := windows.NewLazySystemDLL("advapi32.dll").NewProc("LogonUserW")
	ok, _, _ := check.Call(uintptr(unsafe.Pointer(system.Ptr(c.User))), uintptr(unsafe.Pointer(system.Ptr("."))),
		uintptr(unsafe.Pointer(&pwd[0])), 2, 0, uintptr(unsafe.Pointer(&tok)))
	if ok == 0 {
		return errors.New("Windows 未验证通过，未保存。请核对本地账户密码及账户策略，勿连续尝试")
	}
	defer tok.Close()
	who, err := tok.GetTokenUser()
	if err != nil || who.User.Sid.String() != c.SID {
		return errors.New("验证的账户与配对账户不符")
	}
	current, err := desktop()
	if err != nil || current.SID != c.SID || system.Local(c) != nil {
		return errors.New("当前用户已切换，请重新确认")
	}
	if err = removeCredential(dir); err != nil {
		return err
	}
	if err = system.SaveCredential(dir, c, unsafe.Slice((*byte)(unsafe.Pointer(&pwd[0])), 2*n)); err != nil {
		return err
	}
	return protectedPath(filepath.Join(dir, system.CredentialName), false)
}

func removeCredential(dir string) error {
	var problems []error
	for _, name := range []string{system.CredentialName, system.CredentialName + ".new"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}
