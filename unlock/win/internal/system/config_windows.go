package system

import (
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
	"yaolink.local/unlock/internal/bridge"
)

const (
	Name       = "YaoLinkUnlock"
	Label      = "YaoLink Unlock 3.2 Preview"
	ConfigName = "pairing.dpapi"
	Binary     = "YaoLinkService.exe"
	Provider   = "YaoLinkProvider.dll"
	CLSID      = "{2AA7A276-632C-485D-87CD-6FD94FFCB023}"
	Settings   = "SOFTWARE\\YaoLink\\Unlock"
	COM        = "SOFTWARE\\Classes\\CLSID\\" + CLSID
	Class      = COM + "\\InprocServer32"
	CP         = "SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Authentication\\Credential Providers\\" + CLSID
)

func Ptr(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func Root() (string, error) {
	p, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(p, Name)
	attr, err := windows.GetFileAttributes(Ptr(dir))
	if err != nil && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return "", err
	}
	if err == nil && (attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || attr&windows.FILE_ATTRIBUTE_DIRECTORY == 0) {
		return "", errors.New("安装路径异常，请先检查目录")
	}
	return dir, nil
}
func CreateRoot(path string) error {
	sd, err := windows.SecurityDescriptorFromString("O:BAG:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	return windows.CreateDirectory(Ptr(path), &sa)
}
func dpapi(in []byte, protect bool) ([]byte, error) { return dpapiScope(in, protect, nil) }
func dpapiScope(in []byte, protect bool, scope []byte) ([]byte, error) {
	var entropy *windows.DataBlob
	if len(scope) > 0 {
		entropy = &windows.DataBlob{Size: uint32(len(scope)), Data: &scope[0]}
	}
	if len(in) < 1 || len(in) > 65536 {
		return nil, errors.New("配置长度无效")
	}
	input := windows.DataBlob{Size: uint32(len(in)), Data: &in[0]}
	var out windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(&input, nil, entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN|windows.CRYPTPROTECT_LOCAL_MACHINE, &out)
	} else {
		err = windows.CryptUnprotectData(&input, nil, entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	data := unsafe.Slice(out.Data, out.Size)
	defer clear(data)
	return append([]byte(nil), data...), nil
}
func Save(dir string, c bridge.Config) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	defer clear(raw)
	enc, err := dpapi(raw, true)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, ConfigName)
	tmp := path + ".new"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	_, err = f.Write(enc)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	// A concurrent manager status refresh may briefly hold a non-share-delete
	// handle. Retry only the atomic rename, never the pairing or login.
	for attempt := 0; ; attempt++ {
		err = windows.MoveFileEx(Ptr(tmp), Ptr(path), windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
		if attempt >= 3 || (!errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED)) {
			return err
		}
		time.Sleep(time.Duration(30*(attempt+1)) * time.Millisecond)
	}
}
func Load(dir string) (c bridge.Config, err error) {
	enc, err := os.ReadFile(filepath.Join(dir, ConfigName))
	if err != nil {
		return c, err
	}
	raw, err := dpapi(enc, false)
	if err != nil {
		return c, err
	}
	defer clear(raw)
	err = json.Unmarshal(raw, &c)
	return c, err
}
func Host() (string, error) {
	buf := make([]uint16, 256)
	n := uint32(len(buf))
	if err := windows.GetComputerName(&buf[0], &n); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf), nil
}
func Local(c bridge.Config) error {
	host, err := Host()
	if err != nil {
		return err
	}
	if !strings.EqualFold(c.Host, host) || !strings.HasPrefix(c.SID, "S-1-5-21-") || c.User == "" || strings.ContainsAny(c.User, "\\/\x00") {
		return errors.New("只支持本机 Windows 本地账户")
	}
	sid, domain, kind, err := windows.LookupSID("", host+"\\"+c.User)
	if err != nil || kind != windows.SidTypeUser || sid.String() != c.SID || !strings.EqualFold(domain, host) {
		return errors.New("电脑名或本地账户已改变，请重新配对")
	}
	var p *byte
	if err = windows.NetUserGetInfo(nil, Ptr(c.User), 24, &p); err != nil {
		return fmt.Errorf("无法确认本机账户类型 (%w)", err)
	}
	defer windows.NetApiBufferFree(p)
	if p == nil || *(*uint32)(unsafe.Pointer(p)) != 0 {
		return errors.New("手机登录仅支持本地密码账户，暂不支持 Microsoft 账户")
	}
	return nil
}
func RegString(path, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	value, _, _ := k.GetStringValue(name)
	return value
}
func Enabled(dir string, c bridge.Config) bool {
	return c.Paired() && c.Rehearsed &&
		RegString(CP, "") == Label && strings.EqualFold(RegString(Class, ""), filepath.Join(dir, Provider)) &&
		RegString(Class, "ThreadingModel") == "Apartment" && RegString(Settings, "UserSid") == c.SID && RegString(Settings, "UserName") == c.User
}
func ProcessUser(h windows.Handle) (*windows.SID, error) {
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		return nil, err
	}
	defer tok.Close()
	u, err := tok.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid.Copy()
}
