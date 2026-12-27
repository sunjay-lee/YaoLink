package bridge

import "time"

// WinUser.h power broadcast codes supplied to the service by HandlerEx.
const (
	pbtSuspend         = 0x0004
	pbtResumeCritical  = 0x0006
	PBTResumeSuspend   = 0x0007
	PBTResumeAutomatic = 0x0012
	settleAfterResume  = 2 * time.Second
)

// WakeCycle is an OS observation, never a value supplied by a phone.
// Sleep and Wake are Windows interrupt-time ticks, not wall-clock time.
type WakeCycle struct {
	Sleep, Wake uint64
	Console     uint32
}

// The mobile wait, approval and grant together last less than three minutes.
// Never accept missing, stale or inconsistent system readings as evidence
// that two power events describe the same physical wake.
func (w WakeCycle) recent(interruptTime uint64) bool {
	const maxTicks = uint64(3 * time.Minute / (100 * time.Nanosecond))
	return w.Sleep != 0 && w.Wake > w.Sleep && interruptTime >= w.Wake &&
		interruptTime-w.Wake <= maxTicks && w.Console != 0 && w.Console != ^uint32(0)
}

type resumeState struct {
	suspended bool
	waitUntil time.Time
	cycle     WakeCycle
}

func (s resumeState) stable(now time.Time) bool {
	return !s.suspended && !now.Before(s.waitUntil)
}

// A wake may generate RESUMEAUTOMATIC followed by RESUMESUSPEND when
// Windows first sees local activity. Ignore only a corroborated follow-up,
// never a new automatic wake, an unpaired resume or an unknown notification.
func (b *Broker) PowerEvent(event uint32, cycle WakeCycle, interruptTime uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	s := &b.resume
	if event == PBTResumeSuspend && !s.suspended && cycle.recent(interruptTime) && cycle == s.cycle &&
		(b.peer.PID == 0 || b.peer.Session == cycle.Console) {
		b.expire(now) // No extension of any existing deadline or provider lease.
		return
	}
	b.reset()
	s.cycle = WakeCycle{}
	switch event {
	case pbtSuspend:
		s.suspended = true
	case PBTResumeAutomatic, PBTResumeSuspend, pbtResumeCritical:
		s.suspended = false
		s.waitUntil = now.Add(settleAfterResume)
		if event == PBTResumeAutomatic && cycle.recent(interruptTime) {
			s.cycle = cycle
		}
	}
}

// Never report a prior desktop or offer a login challenge while resuming.
// Keep the WTS call outside the broker lock and recheck its epoch afterwards.
func (b *Broker) consoleStatus(op, state byte, epoch uint64) byte {
	if state == denied || state == rehearsal || (op != readOp && op != loginOp) {
		return state
	}
	stable := func() bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		now := b.now()
		b.expire(now)
		return epoch == b.epoch && b.resume.stable(now)
	}
	if stable() {
		open := b.DesktopActive != nil && b.DesktopActive()
		if stable() {
			if open {
				return unlocked
			}
			return state
		}
	}
	if op == readOp {
		return ok // Waiting for the console.
	}
	return offline
}
