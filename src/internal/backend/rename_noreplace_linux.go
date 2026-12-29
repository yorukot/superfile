//go:build linux

package backend

import "golang.org/x/sys/unix"

// RenameNoReplace moves a path without overwriting an existing destination.
func RenameNoReplace(src, dst string) error {
	return unix.Renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_NOREPLACE)
}
