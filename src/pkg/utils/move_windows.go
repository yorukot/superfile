package utils

import "golang.org/x/sys/windows"

const errCrossDevice = windows.ERROR_NOT_SAME_DEVICE

func renameNoReplace(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	// Without MOVEFILE_REPLACE_EXISTING, which os.Rename sets
	return windows.MoveFileEx(from, to, 0)
}
