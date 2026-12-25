package main

import (
	"os"
	"syscall"
)

func diskFree(dir string) (uint64, error) {
	var s syscall.Statfs_t
	e := syscall.Statfs(dir, &s)
	return s.Bavail * uint64(s.Bsize), e
}
func moveExclusive(a, b string) error {
	if err := os.Link(a, b); err != nil {
		return err
	}
	return os.Remove(a)
}
func isLink(_ string, info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
func pickDir() string                        { return "" }
func dropPaths(_ string) []string            { return nil }
