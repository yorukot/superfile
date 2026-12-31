package internal

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/trash"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
	"github.com/yorukot/superfile/src/internal/undo"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// Cancel typing modal e.g. create file or directory
func (m *model) cancelTypingModal() {
	m.typingModal.textInput.Blur()
	m.typingModal.open = false
}

// Confirm to create file or directory. Returns the topmost path that did not exist before, also after a failure.
func createItem(location, item string) (string, error) {
	if err := checkFileNameValidity(item); err != nil {
		slog.Error("Errow while createItem during item creation", "error", err)
		return "", err
	}
	path := filepath.Join(location, item)
	if !strings.HasSuffix(item, string(filepath.Separator)) {
		path, _ = renameIfDuplicate(path)
		created := firstMissingPath(path)
		if err := os.MkdirAll(filepath.Dir(path), utils.UserDirPerm); err != nil {
			slog.Error("Error while createItem during directory creation", "error", err)
			return created, err
		}
		f, err := os.Create(path)
		if err != nil {
			slog.Error("Error while createItem during file creation", "error", err)
			return created, err
		}
		defer f.Close()
		return created, nil
	}
	created := firstMissingPath(path)
	err := os.MkdirAll(path, utils.UserDirPerm)
	if err != nil {
		slog.Error("Error while createItem during directory creation", "error", err)
	}
	return created, err
}

// firstMissingPath returns the topmost part of path that does not exist, or "" if all of it does.
func firstMissingPath(path string) string {
	missing := ""
	for {
		if _, err := os.Lstat(path); err == nil || filepath.Dir(path) == path {
			return missing
		}
		missing = path
		path = filepath.Dir(path)
	}
}

func (m *model) getCreateCmd() tea.Cmd {
	if !m.typingModal.open {
		return nil
	}

	items := []string{m.typingModal.textInput.Value()}
	location := m.typingModal.location

	reqID := m.nextIoReqCnt()
	slog.Debug("Submitting create request", "id", reqID, "items cnt", len(items))
	m.undoHistory.Begin()
	m.cancelTypingModal()
	return func() tea.Msg {
		return m.createOperation(&m.processBarModel, location, items, reqID)
	}
}

func (m *model) createOperation(
	processBarModel *processbar.Model,
	location string,
	items []string,
	reqID int,
) tea.Msg {
	if len(items) == 0 {
		return NewCreateOperationMsg(processbar.Cancelled, undo.Entry{}, reqID)
	}
	p, err := processBarModel.SendAddProcessMsg(filepath.Base(items[0]), processbar.OpCreate, len(items), true)
	if err != nil {
		slog.Error("Cannot spawn a new process", "error", err)
		return NewCreateOperationMsg(processbar.Failed, undo.Entry{}, reqID)
	}
	var entry undo.Entry
	finalizer := func(state processbar.ProcessState, reqID int) tea.Msg {
		return NewCreateOperationMsg(state, entry, reqID)
	}
	processor := makeCreateProcessor(location, p, processBarModel, &entry)
	msg := m.runFileProcessor(processor, finalizer, items, reqID)
	return msg
}

func makeCreateProcessor(location string,
	process processbar.Process,
	processBarModel *processbar.Model, entry *undo.Entry) processbar.FileListProcessor {
	processorFunction := func(items []string) (processbar.Process, []string) {
		notProcessed := make([]string, 0)
		if len(items) == 0 {
			markProcessDone(process, processBarModel)
			return process, notProcessed
		}

		for i, item := range items {
			created, err := createItem(location, item)
			entry.Created(created)
			if err != nil {
				process.State = processbar.Failed
				slog.Error("Error in create operation", "item", item, "error", err)
				process.ErrorMsg = formatFileError(process.Operation, item, err)
				notProcessed = items[i:]
				break
			}
			process.CurrentFile = filepath.Base(item)
			process.Done++
			processBarModel.TrySendingUpdateProcessMsg(process)
		}

		if process.State != processbar.Failed {
			process.State = processbar.Successful
			markProcessDone(process, processBarModel)
		}
		return process, notProcessed
	}
	return processorFunction
}

// Cancel rename file or directory
func (m *model) cancelRename() {
	panel := m.getFocusedFilePanel()
	panel.Rename.Blur()
	panel.Renaming = false
	m.fileModel.Renaming = false
}

// Connfirm rename file or directory. replace tells if the user agreed to replace an existing item.
func (m *model) confirmRename(replace bool) tea.Cmd {
	panel := m.getFocusedFilePanel()

	// Although we dont expect this to happen based on our current flow
	// Just adding it here to be safe
	if panel.Empty() {
		slog.Error("confirmRename called on empty panel")
		return nil
	}

	oldPath := panel.GetFocusedItem().Location
	newPath := filepath.Join(panel.Location, panel.Rename.Value())

	m.fileModel.Renaming = false
	panel.Rename.Blur()
	panel.Renaming = false
	if oldPath == newPath {
		return nil
	}

	return m.getRenameCmd(renameRequest{oldPath: oldPath, newPath: newPath, replace: replace, hasTrash: m.hasTrash})
}

type renameRequest struct {
	oldPath  string
	newPath  string
	replace  bool // the user agreed to replace an existing item
	hasTrash bool
}

func (m *model) getRenameCmd(req renameRequest) tea.Cmd {
	reqID := m.nextIoReqCnt()
	m.undoHistory.Begin()
	return func() tea.Msg {
		var entry undo.Entry
		err := renameItem(req, &entry)
		if err != nil {
			slog.Error("Error while renaming", "error", err)
		}
		return NewRenameOperationMsg(req, err, entry, reqID)
	}
}

// canTrashReplaced is false for directories, because os.Rename refuses to replace them.
func canTrashReplaced(oldPath, newPath string, hasTrash bool) bool {
	oldInfo, oldErr := os.Lstat(oldPath)
	newInfo, newErr := os.Lstat(newPath)
	return oldErr == nil && newErr == nil && !oldInfo.IsDir() && !newInfo.IsDir() &&
		!os.SameFile(oldInfo, newInfo) && hasTrash && trash.Available(newPath)
}

var errCannotTrashReplaced = errors.New("the existing file could not be moved to the trash can")

func renameItem(req renameRequest, entry *undo.Entry) error {
	oldPath, newPath := req.oldPath, req.newPath
	if req.replace && canTrashReplaced(oldPath, newPath, req.hasTrash) {
		result, err := trash.Move(newPath)
		if err != nil {
			return fmt.Errorf("%w: %w", errCannotTrashReplaced, err)
		}
		entry.Trashed(result)
		if err = utils.MoveNoReplace(oldPath, newPath); err != nil {
			return fmt.Errorf("%w\nThe existing file is in the trash can now", err)
		}
		entry.Moved(oldPath, newPath)
		return nil
	}

	err := utils.MoveNoReplace(oldPath, newPath)
	if req.replace && errors.Is(err, fs.ErrExist) {
		err = os.Rename(oldPath, newPath)
		if err == nil {
			if _, statErr := os.Lstat(oldPath); statErr == nil {
				return nil // both names are the same file, so the system changed nothing
			}
			entry.Note(fmt.Sprintf("The old %s was replaced and is gone.", filepath.Base(newPath)))
		}
	}
	if err != nil {
		return err
	}
	entry.Moved(oldPath, newPath)
	return nil
}

func (m *model) confirmSortOptions() {
	panel := m.getFocusedFilePanel()
	panel.SortKind = m.sortModal.GetSelectedKind()
	m.sortModal.Close()
}

// Cancel search, this will clear all searchbar input
func (m *model) cancelSearch() {
	panel := m.getFocusedFilePanel()
	panel.SearchBar.Blur()
	panel.SearchBar.SetValue("")
}

// Confirm search. This will exit the search bar and filter the files
func (m *model) confirmSearch() {
	panel := m.getFocusedFilePanel()
	panel.SearchBar.Blur()
}

func (m *model) getFocusedFilePanel() *filepanel.Model {
	return m.fileModel.GetFocusedFilePanel()
}
