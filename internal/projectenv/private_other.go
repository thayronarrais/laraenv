//go:build !windows

package projectenv

import "os"

func linked(info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func createPrivate(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
}
