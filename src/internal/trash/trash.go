package trash

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/yorukot/superfile/src/pkg/utils"
)

type Backend string

const (
	BackendFreeDesktop Backend = "freedesktop"
	BackendMacOS       Backend = "macos"
	BackendWindows     Backend = "windows"
)

var ErrUnsupported = errors.New("trash is not supported on this platform")

type Result struct {
	OriginalPath     string
	TrashedPath      string
	Backend          Backend
	StrictlyRecycled bool
}

// Restore moves an item out of the trash. It fails with fs.ErrExist if originalPath is taken.
func Restore(trashedPath, originalPath string) error {
	if err := utils.MoveNoReplace(trashedPath, originalPath); err != nil {
		return err
	}
	if runtime.GOOS == utils.OsLinux {
		trashRoot := filepath.Dir(filepath.Dir(trashedPath))
		infoPath := filepath.Join(trashRoot, "info", filepath.Base(trashedPath)+".trashinfo")
		if err := os.Remove(infoPath); err != nil {
			slog.Warn("Cannot remove trash info of restored item", "path", infoPath, "error", err)
		}
	}
	return nil
}
