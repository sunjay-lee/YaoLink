package platform

import "os"

func DisplayHost() string {
	name, _ := os.Hostname()
	return name
}

func DisplayPC() bool { return false }
