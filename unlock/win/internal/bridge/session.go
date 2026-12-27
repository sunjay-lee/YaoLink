package bridge

import "strings"

// These are the fields preceding LogonTime in the Windows x64 WTSINFOEXW
// level-1 layout. The build checks the offsets against wtsapi32.h.
type ConsoleInfo struct {
	Level   uint32
	Pad     uint32
	Session uint32
	State   uint32
	Flags   int32
	Station [33]uint16
	User    [21]uint16
	Domain  [18]uint16
}

// A physical console can be waiting for the first user, or locked by this
// local account. A different user's lock screen must not accept a grant.
func ConsoleReady(level, session, current, state uint32, flags int32, user, domain string, c Config) bool {
	if level != 1 || session != current || session == 0 || session == ^uint32(0) || state > 1 {
		return false
	}
	if user == "" {
		return domain == ""
	}
	return flags == 0 && strings.EqualFold(user, c.User) && strings.EqualFold(domain, c.Host)
}

// Report an open desktop only for the configured account on this console.
func ConsoleUnlocked(level, session, current, state uint32, flags int32, user, domain string, c Config) bool {
	return level == 1 && session == current && session != 0 && session != ^uint32(0) && state == 0 && flags == 1 &&
		user != "" && domain != "" && strings.EqualFold(user, c.User) && strings.EqualFold(domain, c.Host)
}
