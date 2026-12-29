//go:build darwin

package backend

import "golang.org/x/sys/unix"

// RenameNoReplace moves a path without overwriting an existing destination.
func RenameNoReplace(src, dst string) error {
	return unix.RenamexNp(src, dst, unix.RENAME_EXCL)
}
