package platform

import "errors"

// Developer builds must never change the host session or power state.
func LockPC() error                                                     { return errors.New("仅限 Windows") }
func SleepPC() error                                                    { return errors.New("仅限 Windows") }
func ShutdownPC() error                                                 { return errors.New("仅限 Windows") }
func ShowCountdown(update func(cancel bool) (seconds int, active bool)) {}
