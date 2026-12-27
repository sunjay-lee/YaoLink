package bridge

import (
	"io"
	"net"
	"testing"
)

func TestConsoleUnlocked(t *testing.T) {
	c := Config{Host: "PC", User: "tester"}
	if !ConsoleUnlocked(1, 3, 3, 0, 1, "TESTER", "pc", c) {
		t.Fatal("desktop")
	}
	if ConsoleUnlocked(1, 3, 3, 0, 0, c.User, c.Host, c) || ConsoleUnlocked(1, 3, 1, 0, 1, c.User, c.Host, c) ||
		ConsoleUnlocked(1, 3, 3, 0, 1, "other", c.Host, c) || ConsoleUnlocked(1, 3, 3, 1, 1, c.User, c.Host, c) ||
		ConsoleUnlocked(1, 3, 3, 0, 1, "", "", c) || ConsoleUnlocked(1, 3, 3, 0, 1, c.User, "other", c) {
		t.Fatal("foreign console")
	}
}

func TestDesktopAndCancelledPrompt(t *testing.T) {
	b, _, _ := signedOnline(t)
	queries := 0
	b.DesktopActive = func() bool { queries++; return true }
	b.LoadLocal = func([256]byte, []byte) ([]byte, error) { t.Error("read without approval"); return nil, nil }
	for _, op := range []byte{readOp, loginOp} {
		pipeExchange(t, b, func(c net.Conn, ch []byte) {
			req := request([32]byte{}, ch, op)
			if _, err := c.Write(req[:]); err != nil {
				t.Fatal(err)
			}
			expectEnd(t, c, []byte{denied})
		})
		pipeExchange(t, b, func(c net.Conn, ch []byte) {
			req := request(b.config.StatusKey, ch, op)
			if _, err := c.Write(req[:]); err != nil {
				t.Fatal(err)
			}
			expectEnd(t, c, []byte{unlocked})
		})
	}
	if queries != 2 {
		t.Fatal("WTS queried before peer authentication")
	}
	b.DesktopActive = func() bool { return false }
	pipeExchange(t, b, func(c net.Conn, ch []byte) {
		req := request(b.config.StatusKey, ch, loginOp)
		if _, err := c.Write(req[:]); err != nil {
			t.Fatal(err)
		}
		var msg [1 + 32 + 256]byte
		if _, err := io.ReadFull(c, msg[:]); err != nil || msg[0] != ready {
			t.Fatal("not ready")
		}
		// The phone cancels the biometric prompt and closes the channel.
	})
	if len(b.item.Password) > 0 || len(b.submitted) > 0 {
		t.Fatal("cancel issued a grant")
	}
}
