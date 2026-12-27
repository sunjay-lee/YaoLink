// Command yaolink runs either the regular desktop app or a local-only manager.
package main

import (
	"os"

	"yaolink.local/desktop/internal/desktop"
	"yaolink.local/desktop/internal/platform"
)

func main() {
	if platform.ManagerOnly(os.Args) {
		op, ip, ok := platform.ParseTask(os.Args)
		if !ok {
			os.Exit(1)
		}
		platform.RunLoginTask(op, ip)
		return
	}
	desktop.Run()
}
