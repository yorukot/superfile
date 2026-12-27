package utils

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MoveNoReplace moves a file, link or directory. It fails with fs.ErrExist if dst is taken.
func MoveNoReplace(src, dst string) error {
	err := renameNoReplace(src, dst)
	switch {
	case errors.Is(err, errCrossDevice):
		return moveByCopy(src, dst)
	case errors.Is(err, fs.ErrExist) && onlyCaseDiffers(src, dst):
		return os.Rename(src, dst)
	case err != nil:
		return &os.LinkError{Op: "move", Old: src, New: dst, Err: err}
	}
	return nil
}

// renameIfFree is for systems and filesystems without an atomic rename that never replaces.
// shortcut: replaces an item created right after the check, use the atomic call where a system gets one
func renameIfFree(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return fs.ErrExist
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(src, dst)
}

// onlyCaseDiffers tells if dst is taken by src itself, on a filesystem that ignores case.
func onlyCaseDiffers(src, dst string) bool {
	srcInfo, srcErr := os.Lstat(src)
	dstInfo, dstErr := os.Lstat(dst)
	return srcErr == nil && dstErr == nil && os.SameFile(srcInfo, dstInfo) && strings.EqualFold(src, dst)
}

// moveByCopy copies next to dst first, so that dst is never incomplete. It removes src only after that.
func moveByCopy(src, dst string) error {
	tmp := filepath.Join(filepath.Dir(dst), fmt.Sprintf(".superfile-%d", time.Now().UnixNano()))
	err := copyPath(src, tmp)
	if err == nil {
		err = renameNoReplace(tmp, dst)
	}
	if err != nil {
		if os.RemoveAll(tmp) != nil {
			return fmt.Errorf("failed to copy, remove the incomplete copy %s yourself: %w", tmp, err)
		}
		return fmt.Errorf("failed to copy: %w", err)
	}
	if err := os.RemoveAll(src); err != nil {
		return fmt.Errorf("copied, but failed to remove the original: %w", err)
	}
	return nil
}

func copyPath(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case info.IsDir():
		return copyDir(src, dst, info)
	case !info.Mode().IsRegular():
		return fmt.Errorf("cannot copy special file %s", src)
	default:
		return copyFile(src, dst, info)
	}
}

func copyDir(src, dst string, info os.FileInfo) error {
	if err := os.Mkdir(dst, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := copyPath(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
			return err
		}
	}
	copyAttributes(dst, info)
	return nil
}

func copyFile(src, dst string, info os.FileInfo) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dstFile, srcFile)
	if err = errors.Join(err, dstFile.Close()); err != nil {
		return err
	}
	copyAttributes(dst, info)
	return nil
}

// copyAttributes only logs errors, because filesystems like FAT cannot store every mode.
func copyAttributes(dst string, info os.FileInfo) {
	err := errors.Join(os.Chmod(dst, info.Mode().Perm()), os.Chtimes(dst, info.ModTime(), info.ModTime()))
	if err != nil {
		slog.Warn("Cannot copy mode or time", "path", dst, "error", err)
	}
}
