package utils

import (
	"errors"

	"golang.org/x/sys/unix"
)

const errCrossDevice = unix.EXDEV

func renameNoReplace(src, dst string) error {
	err := unix.Renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_NOREPLACE)
	// Some filesystems and old kernels do not know the flag
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.ENOTSUP) {
		return renameIfFree(src, dst)
	}
	return err
}
