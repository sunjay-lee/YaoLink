package platform

import "net"

// Linux loopback test host only. Windows uses DPAPI.
func Protect(b []byte, _ bool) ([]byte, error)      { return b, nil }
func Adapter(name string, subnet *net.IPNet) string { return name + "/" + subnet.Mask.String() }
