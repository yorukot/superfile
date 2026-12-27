package internal

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

func validateCompressOperation(sources []string) (int, error) {
	totalFiles := 0
	for _, src := range sources {
		stat, err := os.Stat(src)
		if os.IsNotExist(err) {
			return 0, fmt.Errorf("source path does not exist: %s", src)
		}
		if err != nil {
			return 0, fmt.Errorf("cannot access source path %s: %w", src, err)
		}
		if !stat.IsDir() {
			if err = checkFileReadable(src); err != nil {
				slog.Error("the file is not readable", "error", err)
				return 0, fmt.Errorf("the file is not readable: %s", err.Error())
			}
		}
		count, err := countReadableFiles(src)
		if err != nil {
			slog.Error("Error while zip file count files ", "error", err)
			return 0, fmt.Errorf("error while counting files for %s: %s", src, err.Error())
		}
		totalFiles += count
	}
	return totalFiles, nil
}

func (m *model) getCompressSelectedFilesCmd() tea.Cmd {
	panel := m.getFocusedFilePanel()

	if panel.Empty() {
		return nil
	}
	var filesToCompress []string
	var firstFile string

	if panel.SelectedCount() == 0 {
		firstFile = panel.GetFocusedItem().Location
		filesToCompress = append(filesToCompress, firstFile)
	} else {
		firstFile = panel.GetFirstSelectedLocation()
		filesToCompress = panel.GetSelectedLocationsSortedAsVisible()
	}

	reqID := m.nextIoReqCnt()

	return func() tea.Msg {
		zipName, err := getZipArchiveName(filepath.Base(firstFile))
		if err != nil {
			slog.Error("Error in getZipArchiveName", "error", err)
			return NewNotifyModalMsg(notify.New(true, "Invalid zip target name", err.Error(), notify.NoAction),
				reqID)
		}
		zipPath := filepath.Join(panel.Location, zipName)
		totalFiles, err := validateCompressOperation(filesToCompress)
		if err != nil {
			return NewNotifyModalMsg(notify.New(true, "Invalid file/dir to compress", err.Error(), notify.NoAction),
				reqID)
		}
		if err := zipSources(filesToCompress, totalFiles, zipPath, &m.processBarModel); err != nil {
			slog.Error("Error in zipping files", "error", err)
			return NewCompressOperationMsg(processbar.Failed, reqID)
		}
		return NewCompressOperationMsg(processbar.Successful, reqID)
	}
}

// Process bar operations used by zipSources. *processbar.Model satisfies it; tests wrap
// the model to observe the moment a process update is sent.
type compressProcessBar interface {
	SendAddProcessMsg(
		currentFile string, operation processbar.OperationType, total int, blockingSend bool,
	) (processbar.Process, error)
	SendUpdateProcessMsg(p processbar.Process, blockingSend bool) error
	TrySendingUpdateProcessMsg(p processbar.Process)
}

func zipSources(sources []string, totalFiles int, target string, processBar compressProcessBar) error {
	var err error

	p, err := processBar.SendAddProcessMsg(filepath.Base(target), processbar.OpCompress, totalFiles, true)
	if err != nil {
		return fmt.Errorf("cannot spawn process : %w", err)
	}
	_, err = os.Stat(target)
	if err == nil {
		p.ErrorMsg = "File already exists"
		p.State = processbar.Cancelled
		p.DoneTime = time.Now()
		pSendErr := processBar.SendUpdateProcessMsg(p, true)
		if pSendErr != nil {
			slog.Error("Error sending process update", "error", pSendErr)
		}
		return errors.New("file already exists")
	}

	f, err := os.Create(target)
	if err != nil {
		p.State = processbar.Failed
		p.ErrorMsg = err.Error()
		p.DoneTime = time.Now()
		pSendErr := processBar.SendUpdateProcessMsg(p, true)
		if pSendErr != nil {
			slog.Error("Error sending process update", "error", pSendErr)
		}
		return err
	}
	writer := zip.NewWriter(f)

	walkErr := zipSourcesCore(sources, processBar, &p, writer)
	if walkErr != nil {
		p.State = processbar.Failed
		p.ErrorMsg = walkErr.Error()
	}

	// Close the archive before reporting completion. zip.Writer.Close writes the
	// central directory, so until it and the file close have returned the archive
	// on disk is not a valid zip. Reporting success first lets a caller that reacts
	// to the completion update open a half-written archive.
	var resultErr error
	if err := writer.Close(); err != nil {
		slog.Error("Error closing zip writer", "error", err)
		p.State = processbar.Failed
		p.ErrorMsg = err.Error()
		resultErr = err
	}
	if err := f.Close(); err != nil {
		slog.Error("Error closing zip file", "error", err)
		p.State = processbar.Failed
		p.ErrorMsg = err.Error()
		if resultErr == nil {
			resultErr = err
		}
	}
	if resultErr == nil {
		resultErr = walkErr
	}
	if resultErr != nil {
		// A failed compression leaves a partial archive; remove it after both closes
		// have returned so the user is not left with a broken zip on disk.
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			slog.Error("Error removing incomplete archive", "error", err)
		}
	}

	if p.State != processbar.Failed {
		// TODO: User p.SetSuccessful(), p.SetFailed()
		p.State = processbar.Successful
		p.Done = totalFiles
	}
	p.DoneTime = time.Now()
	pSendErr := processBar.SendUpdateProcessMsg(p, true)
	if pSendErr != nil {
		slog.Error("Error sending process update", "error", pSendErr)
	}
	return resultErr
}

func zipSourcesCore(sources []string, processBar compressProcessBar,
	p *processbar.Process, writer *zip.Writer) error {
	for _, src := range sources {
		srcParentDir := filepath.Dir(src)
		err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
			p.CurrentFile = filepath.Base(path)
			if err != nil {
				return err
			}
			relPath, err := filepath.Rel(srcParentDir, path)
			if err != nil {
				return err
			}

			err = writeZipFile(path, relPath, info, writer)
			if err != nil {
				return err
			}

			p.Done++
			processBar.TrySendingUpdateProcessMsg(*p)
			return nil
		})
		if err != nil {
			slog.Error("Error while zip file", "error", err)
			return err
		}
	}
	return nil
}

func writeZipFile(path string, relPath string, info os.FileInfo, writer *zip.Writer) error {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Method = zip.Deflate
	header.Name = relPath
	if info.IsDir() {
		header.Name += "/"
	}
	headerWriter, err := writer.CreateHeader(header)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(headerWriter, file)
	if err != nil {
		return err
	}
	return nil
}

func getZipArchiveName(base string) (string, error) {
	if len(base) == 0 {
		return "", errors.New("empty filename to compress")
	}

	// filepath.Ext treats dotfiles (e.g. ".test") as their entire name being
	// the extension, so naively stripping it would produce ".zip" instead of
	// ".test.zip". If stripping the extension leaves an empty or dot-only
	// basename, fall back to the original name.
	stripped := strings.TrimSuffix(base, filepath.Ext(base))
	if strings.Trim(stripped, ".") == "" {
		stripped = base
	}
	zipName := stripped + ".zip"
	zipName, err := renameIfDuplicate(zipName)
	return zipName, err
}
