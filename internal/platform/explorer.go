package platform

import (
	"sync/atomic"
	"time"
)

// Opening a folder can reuse an existing window or create one asynchronously.
// A slow lookup for an older click must not steal focus from a newer request.
type folderRequests struct{ latest atomic.Uint64 }

func (r *folderRequests) focusOnce(id uint64, deadline time.Time, lookup func() uintptr, raise func(uintptr)) {
	current := func() bool { return id == r.latest.Load() && time.Now().Before(deadline) }
	for current() {
		if hwnd := lookup(); hwnd != 0 {
			if current() {
				raise(hwnd)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
