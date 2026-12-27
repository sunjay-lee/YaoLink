package platform

import (
	"testing"
	"unsafe"
)

func TestDisplayRequiresLocalUnlockedSession(t *testing.T) {
	s := displaySession{Level: 1, Session: 42, State: 0, Flags: 1}
	if unsafe.Offsetof(s.Session) != 8 || unsafe.Offsetof(s.Flags) != 16 || !s.open(42, 42) {
		t.Fatal("invalid WTS info header")
	}
	if s.open(41, 42) || s.open(42, 41) || s.open(41, 41) {
		t.Fatal("session mismatch")
	}
	for _, flags := range []uint32{0, ^uint32(0), 2} {
		bad := s
		bad.Flags = flags
		if bad.open(42, 42) {
			t.Fatal("locked or unknown", flags)
		}
	}
	for _, id := range []uint32{0, ^uint32(0)} {
		bad := s
		bad.Session = id
		if bad.open(id, id) {
			t.Fatal("invalid console", id)
		}
	}
	s.State = 1
	if s.open(42, 42) {
		t.Fatal("inactive")
	}
	s.State = 0
	s.Level = 2
	if s.open(42, 42) {
		t.Fatal("unknown info level")
	}
}
