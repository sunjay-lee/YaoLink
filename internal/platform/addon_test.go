package platform

import "testing"

func TestLocalLoginCommand(t *testing.T) {
	for _, test := range []struct {
		op, ip string
		ok     bool
	}{
		{"install", "192.168.0.34", true}, {"renew", "10.0.0.1", true}, {"pair", "", true},
		{"enable", "", true}, {"disable", "", true}, {"uninstall", "", true}, {"update", "", true},
		{"install", "", false}, {"renew", "127.0.0.1", false}, {"install", "192.168.1.42 --extra", false},
		{"renew", "fe80::1", false}, {"install", "9.9.9.9", false}, {"unlock", "", false},
		{"enable", "10.0.0.1", false}, {"enable\x00", "", false}, {"pause & shutdown", "", false},
	} {
		args := []string{"YaoLink.exe", ManagerFlag, test.op}
		if test.ip != "" {
			args = append(args, test.ip)
		}
		op, ip, ok := ParseTask(args)
		if ok != test.ok || ok && (op != test.op || ip != test.ip) {
			t.Error(args)
		}
	}
	for _, args := range [][]string{nil, {"yaolink"}, {"x", "--unlock-manager"}, {"x", ManagerFlag},
		{"x", ManagerFlag, "enable", ""}, {"x", ManagerFlag, "enable", "unused", "extra"}, {"x", "--tray", "enable"}} {
		if _, _, ok := ParseTask(args); ok {
			t.Error("invalid", args)
		}
	}
}
