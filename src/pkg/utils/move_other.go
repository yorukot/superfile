//go:build !linux && !darwin && !windows

package utils

import "syscall"

const errCrossDevice = syscall.EXDEV

func renameNoReplace(src, dst string) error {
	return renameIfFree(src, dst)
}
