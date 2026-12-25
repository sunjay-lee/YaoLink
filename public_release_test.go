package main

import (
	"bytes"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestPublicResources(t *testing.T) {
	expected := strings.Fields("extension/LICENSE extension/account.js extension/manifest.json extension/metadata.js extension/player.js extension/playlist.js extension/worker.js web/admin.html web/admin.js web/icons.js web/licenses.txt web/link.js web/logo.svg web/phone.html web/phone.js web/ui.css")
	var files []string
	if err := fs.WalkDir(data, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(files, expected) {
		t.Fatalf("unexpected embedded resources: %v", files)
	}
	license, err := os.ReadFile("LICENSE")
	if err != nil || !bytes.Contains(license, []byte("LicenseRef-MITNC-1.0")) {
		t.Fatal("missing project license", err)
	}
	for _, path := range []string{"web/licenses.txt", "extension/LICENSE"} {
		body, err := data.ReadFile(path)
		if err != nil || !bytes.HasPrefix(body, license) {
			t.Errorf("license out of sync in %s", path)
		}
	}
}
func TestWebOptInPersists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	h := newHub()
	if err := h.loadHome(); err != nil {
		t.Fatal(err)
	}
	if h.Home.Web {
		t.Fatal("Web enabled before opt-in")
	}
	h.Home.Web = true
	if err := h.saveHome(); err != nil {
		t.Fatal(err)
	}
	again := newHub()
	if err := again.loadHome(); err != nil {
		t.Fatal(err)
	}
	if !again.Home.Web {
		t.Fatal("stored Web setting was lost")
	}
}
