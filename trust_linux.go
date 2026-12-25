package main

// Linux loopback test host only. Windows uses DPAPI.
func protect(b []byte, _ bool) ([]byte, error) { return b, nil }
func adapter(n network) string                 { return n.Name + "/" + n.subnet.Mask.String() }
