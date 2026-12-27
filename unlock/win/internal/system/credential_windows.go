package system

import (
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"yaolink.local/unlock/internal/bridge"
	"yaolink.local/unlock/internal/envelope"
)

// Keep the old filename so removal also deletes previous versions. No
// fallback reader: an older, machine-only record cannot open under v3.
const CredentialName = "local-login.dpapi"

func credentialScope(c bridge.Config) []byte {
	h := sha256.New()
	h.Write([]byte("YaoLinkLocalCredential-v3\x00" + c.SID + "\x00" + c.PhoneIP + "\x00"))
	h.Write(c.PhoneKey)
	h.Write(c.Certificate)
	h.Write(c.StatusKey[:])
	return h.Sum(nil)
}

func createSealed(path string, c bridge.Config, plain []byte) error {
	if !c.Paired() || !c.Rehearsed {
		return errors.New("请先完成配对与指纹验证")
	}
	scope := credentialScope(c)
	defer clear(scope)
	record, err := envelope.Seal(c.PhoneKey, scope, plain)
	if err != nil {
		return err
	}
	defer clear(record)
	enc, err := dpapiScope(record, true, scope)
	if err != nil {
		return err
	}
	defer clear(enc)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(enc)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		os.Remove(path)
	}
	return err
}

func SaveCredential(dir string, c bridge.Config, plain []byte) error {
	return createSealed(filepath.Join(dir, CredentialName), c, plain)
}

func readRecord(dir string, c bridge.Config) ([]byte, error) {
	if !Enabled(dir, c) || Local(c) != nil {
		return nil, errors.New("登录未启用")
	}
	path := filepath.Join(dir, CredentialName)
	attr, err := windows.GetFileAttributes(Ptr(path))
	if err != nil || attr&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return nil, errors.New("本机记录不可读")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	enc, err := io.ReadAll(io.LimitReader(f, 65537))
	defer clear(enc)
	if err != nil {
		return nil, err
	}
	scope := credentialScope(c)
	defer clear(scope)
	return dpapiScope(enc, false, scope)
}

func CredentialChallenge(dir string, c bridge.Config) ([256]byte, error) {
	record, err := readRecord(dir, c)
	if err != nil {
		return [256]byte{}, err
	}
	defer clear(record)
	return envelope.Challenge(record)
}

// Broker serializes approvals. Rotate both shares before issuing a grant.
// A pending or replayed response to the previous record can no longer open it.
func LoadCredential(dir string, c bridge.Config, wrapped [256]byte, part []byte) ([]byte, error) {
	record, err := readRecord(dir, c)
	if err != nil {
		return nil, err
	}
	defer clear(record)
	scope := credentialScope(c)
	defer clear(scope)
	pwd, err := envelope.Open(record, scope, wrapped[:], part)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, CredentialName)
	next := path + ".new"
	if err = createSealed(next, c, pwd); err != nil {
		clear(pwd)
		return nil, err
	}
	defer os.Remove(next)
	for attempt := 0; attempt < 4; attempt++ {
		if !Enabled(dir, c) {
			err = errors.New("授权已撤销")
			break
		}
		err = windows.MoveFileEx(Ptr(next), Ptr(path), windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
		if err == nil {
			return pwd, nil
		}
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	clear(pwd)
	return nil, err
}
