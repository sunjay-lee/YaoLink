package platform

import (
	"os"
	"syscall"
)

func DiskFree(dir string) (uint64, error) {
	var s syscall.Statfs_t
	e := syscall.Statfs(dir, &s)
	return s.Bavail * uint64(s.Bsize), e
}
func MoveExclusive(a, b string) error {
	if err := os.Link(a, b); err != nil {
		return err
	}
	return os.Remove(a)
}
func IsLink(_ string, info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
func PickDir() string                        { return "" }
func DropPaths(_ string) []string            { return nil }
