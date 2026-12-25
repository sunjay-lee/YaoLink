package desktop

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"yaolink.local/desktop/internal/platform"
	"yaolink.local/desktop/ui"
)

// Keep exported code next to the running binary, independent of the working directory.
func export() (string, error) {
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	return exportAt(filepath.Join(filepath.Dir(exe), "Extension"))
}
func exportAt(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return dir, errors.New("请将 EXE 放在可写的独立目录")
	}
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || platform.IsLink(dir, st) {
		return dir, errors.New("Extension 必须是本机普通文件夹")
	}
	list, e := ui.Files.ReadDir("extension")
	if e != nil {
		return dir, e
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return dir, e
	}
	own := false
	if len(entries) > 0 {
		b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		var m struct{ Name string }
		own = err == nil && json.Unmarshal(b, &m) == nil && strings.HasPrefix(m.Name, "YaoLink")
		if !own {
			return dir, errors.New("Extension 已包含其他内容，请将 EXE 放到单独的文件夹后重试")
		}
	}
	// Replace via a temporary file so existing hard links cannot modify unrelated files.
	for _, f := range list {
		to := filepath.Join(dir, f.Name())
		b, err := ui.Files.ReadFile("extension/" + f.Name())
		if err != nil {
			return dir, err
		}
		if st, err := os.Lstat(to); err == nil {
			if !st.Mode().IsRegular() || platform.IsLink(to, st) {
				return dir, errors.New("扩展目录中存在链接或特殊文件")
			}
			old, err := os.ReadFile(to)
			if err == nil && bytes.Equal(old, b) {
				continue
			}
		}
		temp, err := os.CreateTemp(dir, ".update-*")
		if err != nil {
			return dir, err
		}
		_, err = temp.Write(b)
		if e := temp.Close(); e != nil && err == nil {
			err = e
		}
		if err == nil {
			err = os.Rename(temp.Name(), to)
		}
		if err != nil {
			os.Remove(temp.Name())
			return dir, err
		}
	}
	return dir, nil
}
