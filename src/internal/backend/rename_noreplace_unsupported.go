//go:build !darwin && !linux && !windows

package backend

import "errors"

// RenameNoReplace moves a path without overwriting an existing destination.
func RenameNoReplace(_, _ string) error {
	return errors.ErrUnsupported
}
