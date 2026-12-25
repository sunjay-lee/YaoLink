package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExportAdjacent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "中文目录", "Extension")
	for i := 0; i < 2; i++ {
		p, err := exportAt(dir)
		if err != nil || p != dir {
			t.Fatal(err)
		}
	}
	if _, e := os.Stat(filepath.Join(dir, "manifest.json")); e != nil {
		t.Fatal(e)
	}
	other := t.TempDir()
	f := filepath.Join(other, "manifest.json")
	os.WriteFile(f, []byte(`{"name":"Other"}`), 0600)
	if _, e := exportAt(other); e == nil {
		t.Fatal("unrelated extension overwritten")
	}
}
