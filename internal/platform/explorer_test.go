package platform

import (
	"testing"
	"time"
)

func TestFolderFocusOnce(t *testing.T) {
	for _, tt := range []struct {
		name    string
		readyAt int
	}{
		{"reuse", 1},
		{"new window", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var r folderRequests
			checks, raised := 0, 0
			r.focusOnce(r.latest.Add(1), time.Now().Add(time.Second), func() uintptr {
				checks++
				if checks < tt.readyAt {
					return 0
				}
				return 37
			}, func(hwnd uintptr) {
				if hwnd != 37 {
					t.Errorf("wrong window %d", hwnd)
				}
				raised++
			})
			if checks != tt.readyAt || raised != 1 {
				t.Fatalf("checks %d, raised %d", checks, raised)
			}
		})
	}
}

func TestFolderFocusIgnoresSupersededAndExpiredRequests(t *testing.T) {
	var r folderRequests
	stale := func(hwnd uintptr) { t.Fatalf("unexpected activation %d", hwnd) }
	r.focusOnce(r.latest.Add(1), time.Now().Add(time.Second), func() uintptr {
		r.latest.Add(1) // another request arrived during the shell lookup
		return 37
	}, stale)
	r.focusOnce(r.latest.Add(1), time.Now().Add(-time.Second), func() uintptr {
		t.Fatal("lookup after deadline")
		return 0
	}, stale)
}
