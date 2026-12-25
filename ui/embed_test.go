package ui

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
	if err := fs.WalkDir(Files, ".", func(path string, d fs.DirEntry, err error) error {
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
	license, err := os.ReadFile("../LICENSE")
	if err != nil || !bytes.Contains(license, []byte("LicenseRef-MITNC-1.0")) {
		t.Fatal("missing project license", err)
	}
	for _, path := range []string{"web/licenses.txt", "extension/LICENSE"} {
		body, err := Files.ReadFile(path)
		if err != nil || !bytes.HasPrefix(body, license) {
			t.Errorf("license out of sync in %s", path)
		}
	}
}
