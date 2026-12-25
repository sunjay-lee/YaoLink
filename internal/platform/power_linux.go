package platform

import "errors"

// Never initiate a host shutdown from a Linux developer build.
func ShutdownPC() error                                                 { return errors.New("仅限 Windows") }
func ShowCountdown(update func(cancel bool) (seconds int, active bool)) {}
