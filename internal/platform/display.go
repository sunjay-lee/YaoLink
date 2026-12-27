package platform

// Prefix of WTSINFOEXW on Windows x64. The union at offset 8 is aligned
// to 64 bits. Read only the session identity, state and lock flag.
type displaySession struct {
	Level, Pad, Session, State, Flags uint32
}

func (s displaySession) open(process, console uint32) bool {
	const active, unlocked = 0, 1 // WTSActive and WTS_SESSIONSTATE_UNLOCK
	return process != 0 && process != ^uint32(0) && process == console &&
		s.Level == 1 && s.Session == process && s.State == active && s.Flags == unlocked
}
