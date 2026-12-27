package utils

import (
	"errors"

	"golang.org/x/sys/unix"
)

const errCrossDevice = unix.EXDEV

func renameNoReplace(src, dst string) error {
	err := unix.RenamexNp(src, dst, unix.RENAME_EXCL)
	// Some filesystems, such as network shares, do not know the flag
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EINVAL) {
		return renameIfFree(src, dst)
	}
	return err
}
