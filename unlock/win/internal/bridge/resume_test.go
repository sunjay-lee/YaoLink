package bridge

import (
	"bytes"
	"net"
	"testing"
	"time"
)

var wake = WakeCycle{Sleep: 100_000_000, Wake: 200_000_000, Console: 1}

func expectWakeStatus(t *testing.T, b *Broker, op, want byte) {
	t.Helper()
	pipeExchange(t, b, func(c net.Conn, ch []byte) {
		req := request(b.config.StatusKey, ch, op)
		if _, err := c.Write(req[:]); err != nil {
			t.Fatal(err)
		}
		expectEnd(t, c, []byte{want})
	})
}

func TestResumeWaitsForStableDesktopAndFreshProvider(t *testing.T) {
	b, now := online(t)
	_, old := start(b)
	b.DesktopActive = func() bool { return true }
	b.PowerEvent(pbtSuspend, WakeCycle{}, 0)
	*now = now.Add(time.Minute)
	b.Pipe(console, poll)
	expectWakeStatus(t, b, readOp, ok)
	expectWakeStatus(t, b, loginOp, offline)

	b.PowerEvent(PBTResumeAutomatic, wake, wake.Wake+1)
	*now = now.Add(settleAfterResume - time.Millisecond)
	b.Pipe(console, poll)
	expectWakeStatus(t, b, readOp, ok)
	expectWakeStatus(t, b, loginOp, offline)
	*now = now.Add(time.Millisecond)
	expectWakeStatus(t, b, readOp, unlocked)
	b.DesktopActive = func() bool { return false }
	expectWakeStatus(t, b, readOp, ok)
	b.Pipe(console, poll)
	expectWakeStatus(t, b, readOp, ready)
	if b.submit(old, password) != offline {
		t.Fatal("pre-sleep challenge was accepted")
	}
	// A transition during the WTS query cannot return a stale unlocked status.
	b.DesktopActive = func() bool { b.PowerEvent(pbtSuspend, WakeCycle{}, 0); return true }
	expectWakeStatus(t, b, readOp, ok)
	expectWakeStatus(t, b, loginOp, offline)
}

func TestOnlySameWakePreservesFreshApproval(t *testing.T) {
	b, now, key := signedOnline(t)
	calls := 0
	b.Granted = func() { calls++ }
	b.PowerEvent(PBTResumeAutomatic, wake, wake.Wake+1)
	*now = now.Add(settleAfterResume)
	b.Pipe(console, poll)
	state, epoch := start(b)
	if state != ready {
		t.Fatal("no fresh challenge")
	}
	r := prepareReply(t, b, loginOp)
	sig := signature(t, key, loginOp, r)
	b.PowerEvent(PBTResumeSuspend, wake, wake.Wake+22_000_000)
	if calls != 0 || r.submit(b, loginOp, epoch, sig) != ok || calls != 1 {
		t.Fatal("follow-up notification lost valid approval or invoked display prematurely")
	}
	until := b.item.Until
	if until.Sub(*now) != 15*time.Second {
		t.Fatal("grant TTL changed")
	}
	*now = now.Add(time.Second)
	b.PowerEvent(PBTResumeSuspend, wake, wake.Wake+33_000_000)
	if b.epoch != epoch || b.item.Until != until || calls != 1 {
		t.Fatal("grant changed")
	}
	resp := b.Pipe(console, poll)
	claim := [17]byte{2}
	copy(claim[1:], resp[1:17])
	if resp[0] != 1 || b.Pipe(console, claim)[0] != 2 || b.Pipe(console, claim)[0] != 0 {
		t.Fatal("single use violated")
	}
}

func TestResumeInvalidation(t *testing.T) {
	for _, cause := range []string{"suspend", "automatic again", "session", "unknown", "critical", "no samples", "no automatic", "different wake", "different sleep", "different console", "stale", "future sample", "expired provider"} {
		t.Run(cause, func(t *testing.T) {
			b, now := online(t)
			if cause != "no automatic" {
				b.PowerEvent(PBTResumeAutomatic, wake, wake.Wake+1)
				*now = now.Add(settleAfterResume)
				b.Pipe(console, poll)
			}
			_, ep := start(b)
			if b.submit(ep, password) != ok {
				t.Fatal("grant failed")
			}
			raw := b.item.Password
			claim := [17]byte{2}
			copy(claim[1:], b.item.ID[:])
			cycle, stamp, event := wake, wake.Wake+30_000_000, uint32(PBTResumeSuspend)
			switch cause {
			case "suspend":
				event = pbtSuspend
			case "automatic again":
				event = PBTResumeAutomatic
			case "session":
				b.Invalidate()
			case "unknown":
				event = 0xbeef
			case "critical":
				event = pbtResumeCritical
			case "no samples":
				cycle = WakeCycle{}
			case "different wake":
				cycle.Wake++
			case "different sleep":
				cycle.Sleep++
			case "different console":
				cycle.Console++
			case "stale":
				stamp = wake.Wake + 1_800_000_001
			case "future sample":
				stamp = wake.Wake - 1
			case "expired provider":
				*now = now.Add(5 * time.Second)
			}
			b.PowerEvent(event, cycle, stamp)
			if b.epoch == ep || len(b.item.Password) != 0 || !bytes.Equal(raw, make([]byte, len(password))) ||
				b.Pipe(console, claim)[0] != 0 {
				t.Fatal("grant survived a boundary")
			}
			if len(b.submitted) != 1 {
				t.Fatal("rate limits reset")
			}
		})
	}
}

func TestSameResumeCannotExtendGrant(t *testing.T) {
	b, now := online(t)
	b.PowerEvent(PBTResumeAutomatic, wake, wake.Wake)
	*now = now.Add(settleAfterResume)
	b.Pipe(console, poll)
	_, ep := start(b)
	if b.submit(ep, password) != ok {
		t.Fatal("grant failed")
	}
	for i := 1; i <= 15; i++ {
		*now = now.Add(time.Second)
		b.PowerEvent(PBTResumeSuspend, wake, wake.Wake+uint64(2+i)*10_000_000)
		got := b.Pipe(console, poll)[0]
		if (i < 15 && got != 1) || (i == 15 && got != 0) {
			t.Fatalf("after %ds: %d", i, got)
		}
	}
}
