package main

import "errors"

// Never initiate a host shutdown from a Linux developer build.
func shutdownPC() error                 { return errors.New("仅限 Windows") }
func countdownWindow(h *hub, id string) {}
