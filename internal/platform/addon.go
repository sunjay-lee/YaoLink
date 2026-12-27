package platform

import "net/netip"

// Exact internal task language. No paths, URLs, commands, secrets, or
// user-provided labels are accepted or forwarded to the elevated process.
const ManagerFlag = "--local-login-task"

type LoginState struct {
	State        string
	Pairing      string // Display only. Privileged actions always re-read the protected record.
	Enabled      bool
	NeedsUpdate  bool
	LastApproval string
	Networks     []string
}

func ValidTask(op, ip string) bool {
	switch op {
	case "install", "renew":
		a, err := netip.ParseAddr(ip)
		return err == nil && a.Is4() && a.IsPrivate() && a.String() == ip
	case "pair", "enable", "disable", "update", "uninstall":
		return ip == ""
	}
	return false
}
func ManagerOnly(args []string) bool {
	return len(args) > 1 && args[1] == ManagerFlag
}
func ParseTask(args []string) (op, ip string, ok bool) {
	if !ManagerOnly(args) || len(args) < 3 || len(args) > 4 {
		return
	}
	if len(args) == 4 {
		ip = args[3]
		if ip == "" {
			return
		}
	}
	op = args[2]
	return op, ip, ValidTask(op, ip)
}
