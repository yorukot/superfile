package internal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/trash"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/spferror"
	"github.com/yorukot/superfile/src/pkg/utils"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"

	tea "charm.land/bubbletea/v2"

	"github.com/atotto/clipboard"
)

// Processes any standard (f.e. deletion) operation with a list of files
func (m *model) runFileProcessor(processor processbar.FileListProcessor,
	finalizer processbar.ProcessFinalizer,
	items []string,
	reqID int,
) tea.Msg {
	slog.Debug("Lock mutex for modal error window")
	m.mutexErrorModal.Lock()
	result, toDo := processor(items)
	if result.State == processbar.Failed && len(toDo) > 0 {
		// we unlock mutexErrorModal on dispatch SpfErrorModalUpdateMsg
		errorModel := spferror.New(true,
			"Error",
			result.ErrorMsg, spferror.NewFileListError(toDo, processor, finalizer))
		return NewSpfErrorModalMsg(errorModel, reqID)
	}
	slog.Debug("Unlock mutex for modal error window")
	m.mutexErrorModal.Unlock()
	return finalizer(result.State, reqID)
}

func markProcessDone(process processbar.Process, processBarModel *processbar.Model) {
	process.DoneTime = time.Now()
	err := processBarModel.SendUpdateProcessMsg(process, true)
	if err != nil {
		slog.Error("Failed to send final delete operation update", "error", err)
	}
}

func formatFileError(filePath string, err error) string {
	var e *os.LinkError
	if errors.As(err, &e) {
		return fmt.Sprintf("Deleting %s: \n%s", filePath, e.Err.Error())
	}
	return err.Error()
}

// Create a file in the currently focus file panel
// TODO: Fix it. It doesn't creates a new file. It just opens a file model,
// that allows you to create a file. Actual creation happens here - createItem() in handle_modal.go
func (m *model) panelCreateNewFile() {
	panel := m.getFocusedFilePanel()

	m.typingModal.location = panel.Location
	m.typingModal.open = true
	m.typingModal.textInput = common.GenerateNewFileTextInput()
	m.firstTextInput = true
}

// TODO : This function does not needs the entire model. Only pass the panel object
func (m *model) IsRenamingConflicting() bool {
	// TODO : Replace this with m.getCurrentFilePanel() everywhere
	panel := m.getFocusedFilePanel()
	if panel.ElemCount() == 0 {
		slog.Error("IsRenamingConflicting() being called on empty panel")
		return false
	}
	oldPath := panel.GetFocusedItem().Location
	newPath := filepath.Join(panel.Location, panel.Rename.Value())

	if oldPath == newPath {
		return false
	}

	_, err := os.Stat(newPath)
	return err == nil
}

// TODO: Remove channel messaging and use tea.Cmd
func (m *model) warnModalForRenaming() tea.Cmd {
	reqID := m.nextIoReqCnt()
	slog.Debug("Submitting rename notify model request", "reqID", reqID)
	res := func() tea.Msg {
		notifyModel := notify.New(true,
			common.SameRenameWarnTitle,
			common.SameRenameWarnContent,
			notify.RenameAction)
		return NewNotifyModalMsg(notifyModel, reqID)
	}
	return res
}

// Rename file where the cusror is located
// TODO: Fix this. It doesn't do any rename, just opens the rename text input
// Actual rename happens at confirmRename() in handle_modal.go
func (m *model) panelItemRename() {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return
	}

	cursorPos := -1
	nameRunes := []rune(panel.GetFocusedItem().Name)
	nameLen := len(nameRunes)
	for i := nameLen - 1; i >= 0; i-- {
		if nameRunes[i] == '.' {
			cursorPos = i
			break
		}
	}
	if cursorPos == -1 || cursorPos == 0 && nameLen > 0 || panel.GetFocusedItem().Directory {
		cursorPos = nameLen
	}

	m.fileModel.Renaming = true
	panel.Renaming = true
	m.firstTextInput = true
	// TODO: Don't re-create a new model on each rename. Don't create
	// unnecessary gargage for collection. Reuse the existing model.
	// Maintain its state, dimensions. Update its cursor and text when needed
	panel.Rename = common.GenerateRenameTextInput(
		m.fileModel.SinglePanelWidth-common.InnerPadding,
		cursorPos,
		panel.GetFocusedItem().Name)
}

func (m *model) getDeleteCmd(permDelete bool) tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}

	var items []string
	if panel.PanelMode == filepanel.SelectMode {
		items = panel.GetSelectedLocationsSortedAsVisible()
	} else {
		items = []string{panel.GetFocusedItem().Location}
	}

	useTrash := m.hasTrash && trash.Available(panel.Location) && !permDelete

	reqID := m.nextIoReqCnt()
	slog.Debug("Submitting delete request", "id", reqID, "items cnt", len(items))
	return func() tea.Msg {
		return m.deleteOperation(&m.processBarModel, items, useTrash, reqID)
	}
}

func (m *model) deleteOperation(processBarModel *processbar.Model, items []string, useTrash bool, reqID int) tea.Msg {
	if len(items) == 0 {
		return NewDeleteOperationMsg(processbar.Cancelled, reqID)
	}
	p, err := processBarModel.SendAddProcessMsg(filepath.Base(items[0]), processbar.OpDelete, len(items), true)
	if err != nil {
		slog.Error("Cannot spawn a new process", "error", err)
		return NewDeleteOperationMsg(processbar.Failed, reqID)
	}
	finalizer := func(state processbar.ProcessState, reqID int) tea.Msg { return NewDeleteOperationMsg(state, reqID) }
	processor := makeDeleteProcessor(p, processBarModel, useTrash)
	msg := m.runFileProcessor(processor, finalizer, items, reqID)
	return msg
}

func makeDeleteProcessor(process processbar.Process,
	processBarModel *processbar.Model,
	useTrash bool) processbar.FileListProcessor {
	processorFunction := func(items []string) (processbar.Process, []string) {
		notProcessed := make([]string, 0)
		if len(items) == 0 {
			markProcessDone(process, processBarModel)
			return process, notProcessed
		}
		deleteFunc := os.RemoveAll
		if useTrash {
			deleteFunc = func(item string) error {
				_, err := trash.Move(item)
				return err
			}
		}
		for i, item := range items {
			err := deleteFunc(item)
			if err != nil {
				process.State = processbar.Failed
				slog.Error("Error in delete operation", "item", item, "useTrash", useTrash, "error", err)
				process.ErrorMsg = formatFileError(item, err)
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

func (m *model) getDeleteTriggerCmd(deletePermanent bool) tea.Cmd {
	panel := m.getFocusedFilePanel()
	if (panel.PanelMode == filepanel.SelectMode && panel.SelectedCount() == 0) ||
		(panel.PanelMode == filepanel.BrowserMode && panel.Empty()) {
		return nil
	}

	reqID := m.nextIoReqCnt()

	return func() tea.Msg {
		title := common.TrashWarnTitle
		content := common.TrashWarnContent
		action := notify.DeleteAction

		if !m.hasTrash || !trash.Available(panel.Location) || deletePermanent {
			title = common.PermanentDeleteWarnTitle
			content = common.PermanentDeleteWarnContent
			action = notify.PermanentDeleteAction
		}
		return NewNotifyModalMsg(notify.New(true, title, content, action), reqID)
	}
}

// Copy directory or file's path to superfile's clipboard
// set cut to true/false accordingly
func (m *model) copySingleItem(cut bool) {
	panel := m.getFocusedFilePanel()
	m.clipboard.Reset(cut)
	if panel.Empty() {
		return
	}
	slog.Debug("handle_file_operations.copySingleItem", "cut", cut,
		"panel location", panel.GetFocusedItem().Location)
	m.clipboard.Add(panel.GetFocusedItem().Location)
}

// Copy all selected file or directory's paths to the clipboard
func (m *model) copyMultipleItem(cut bool) {
	panel := m.getFocusedFilePanel()
	m.clipboard.Reset(cut)
	if panel.SelectedCount() == 0 {
		return
	}
	items := panel.GetSelectedLocationsSortedAsVisible()
	slog.Debug("handle_file_operations.copyMultipleItem", "cut", cut,
		"panel selected files", items)
	m.clipboard.SetItems(items)
}

func (m *model) getPasteItemCmd() tea.Cmd {
	copyItems := m.clipboard.PruneInaccessibleItemsAndGet()
	cut := m.clipboard.IsCut()
	if len(copyItems) == 0 {
		return nil
	}

	reqID := m.nextIoReqCnt()
	panelLocation := m.getFocusedFilePanel().Location

	slog.Debug("Submitting pasteItems request", "id", reqID, "items cnt", len(copyItems), "dest", panelLocation)
	return func() tea.Msg {
		err := validatePasteOperation(panelLocation, copyItems, cut)
		if err != nil {
			return NewNotifyModalMsg(notify.New(true, "Invalid paste location", err.Error(), notify.NoAction),
				reqID)
		}
		return m.executePasteOperation(&m.processBarModel, panelLocation, copyItems, cut, reqID)
	}
}

func validatePasteOperation(panelLocation string, copyItems []string, cut bool) error {
	// Check if trying to paste into source or subdirectory for both cut and copy operations
	for _, srcPath := range copyItems {
		// Check if trying to cut and paste into the same directory - this would be a no-op
		// and could potentially cause issues, so we prevent it
		if filepath.Dir(srcPath) == panelLocation && cut {
			return fmt.Errorf("cannot paste into parent directory of source, srcPath : %v, panelLocation : %v",
				srcPath, panelLocation)
		}
		if cut && srcPath == panelLocation {
			return errors.New("cannot paste a directory into itself")
		}

		if isAncestor(srcPath, panelLocation) {
			return fmt.Errorf("cannot %s and paste a directory into itself or its subdirectory",
				getCopyOrCutOperationName(cut))
		}
	}

	return nil
}

func makePasteProcessor(process processbar.Process,
	processBarModel *processbar.Model,
	panelLocation string, cut bool,
) processbar.FileListProcessor {
	processorFunction := func(items []string) (processbar.Process, []string) {
		notProcessed := make([]string, 0)
		if len(items) == 0 {
			markProcessDone(process, processBarModel)
			return process, notProcessed
		}
		var err error
		for i, filePath := range items {
			errMessage := "cut item error"
			if cut && !isExternalDiskPath(filePath) {
				err = moveElement(filePath, filepath.Join(panelLocation, filepath.Base(filePath)))
			} else {
				// TODO : These error cases are hard to test. We have to somehow make the paste operations fail,
				// which is time consuming and manual. We should test these with automated testcases
				// UPD: use "chattr +i" for target catalog to fail past opeations
				err = pasteDir(filePath, filepath.Join(panelLocation, filepath.Base(filePath)),
					&process, cut, processBarModel)
				if err != nil {
					errMessage = "paste item error"
				}
			}

			process.CurrentFile = filepath.Base(filePath)
			if err != nil {
				process.State = processbar.Failed
				slog.Error(errMessage, "error", err)
				slog.Debug("model.pasteItem - paste failure", "error", err,
					"current item", filePath, "errMessage", errMessage)
				process.ErrorMsg = formatFileError(filePath, err)
				notProcessed = items[i:]
				break
			}
			processBarModel.TrySendingUpdateProcessMsg(process)
		}
		if process.State != processbar.Failed {
			process.State = processbar.Successful
			process.Done = process.Total
			markProcessDone(process, processBarModel)
		}
		return process, notProcessed
	}
	return processorFunction
}

func (m *model) executePasteOperation(processBarModel *processbar.Model,
	panelLocation string, items []string, cut bool, reqID int,
) tea.Msg {
	if len(items) == 0 {
		return NewPasteOperationMsg(processbar.Cancelled, reqID)
	}
	var operation processbar.OperationType
	if cut {
		operation = processbar.OpCut
	} else {
		operation = processbar.OpCopy
	}

	p, err := processBarModel.SendAddProcessMsg(
		filepath.Base(items[0]),
		operation,
		getTotalFilesCnt(items), true)
	if err != nil {
		slog.Error("Cannot spawn a new process", "error", err)
		return NewPasteOperationMsg(processbar.Failed, reqID)
	}
	finalizer := func(state processbar.ProcessState, reqId int) tea.Msg { return NewPasteOperationMsg(state, reqId) }
	processor := makePasteProcessor(p, processBarModel, panelLocation, cut)
	msg := m.runFileProcessor(processor, finalizer, items, reqID)
	return msg
}

func getTotalFilesCnt(copyItems []string) int {
	totalFiles := 0
	for _, folderPath := range copyItems {
		// TODO : Fix this. This is inefficient
		// In case of a cut operations for a directory with a lot of files
		// we are unnecessarily walking the whole directory recursively
		// while os will just perform a rename
		// So instead of few operations this will cause the cut paste
		// to read the whole directory recursively
		// we should avoid doing this.
		// Although this allows us a more detailed progress tracking
		// this make the copy/cut more inefficient
		// instead, we could just track progress based on total items in
		// copyItems
		// efficiency should be prioritized over more detailed feedback.
		count, err := countFiles(folderPath)
		if err != nil {
			slog.Error("Error in countFiles", "error", err)
			continue
		}
		totalFiles += count
	}
	return totalFiles
}

// Extract compressed file
// TODO : err should be returned and properly handled by the caller
func (m *model) getExtractFileCmd() tea.Cmd {
	panel := m.getFocusedFilePanel()
	if panel.Empty() {
		return nil
	}

	item := panel.GetFocusedItem().Location

	ext := strings.ToLower(filepath.Ext(item))
	if !common.IsExtensionExtractable(ext) {
		slog.Error("Error unexpected file", "extension type", ext, "item", item, "error", errors.ErrUnsupported)
		return nil
	}
	reqID := m.nextIoReqCnt()

	slog.Debug("Submitting Extract file request", "reqID", reqID, "item", item)

	return func() tea.Msg {
		outputDir := common.FileNameWithoutExtension(item)
		outputDir, err := renameIfDuplicate(outputDir)
		if err != nil {
			slog.Error("Error while renaming for duplicates", "error", err)
			return NewExtractOperationMsg(processbar.Failed, reqID)
		}

		err = os.MkdirAll(
			outputDir,
			utils.ExtractedDirMode,
		)
		if err != nil {
			slog.Error("Error while making directory for extracting files", "error", err)
			return NewExtractOperationMsg(processbar.Failed, reqID)
		}
		err = extractCompressFile(item, outputDir, &m.processBarModel)
		if err != nil {
			slog.Error("Error extract file", "error", err)
			return NewExtractOperationMsg(processbar.Failed, reqID)
		}
		return NewExtractOperationMsg(processbar.Successful, reqID)
	}
}

func checkFileReadable(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	return nil
}

// getSelectedOrFocusedPaths returns the newline-separated locations of all selected items in the panel,
// or the focused item's location if no items are selected.
func (m *model) getSelectedOrFocusedPaths(panel *filepanel.Model) string {
	if panel.SelectedCount() > 0 {
		return strings.Join(panel.GetSelectedLocationsSortedAsVisible(), "\n")
	}
	return panel.GetFocusedItem().Location
}

// chooserFileWriteAndQuit writes the given path string to variable.ChooserFile and initiates quitting the model.
func (m *model) chooserFileWriteAndQuit(path string) error {
	// Attempt to write to the file
	err := os.WriteFile(variable.ChooserFile, []byte(path), utils.ConfigFilePerm)
	if err != nil {
		return err
	}
	m.modelQuitState = quitInitiated
	return nil
}

// openFileWithEditor opens the selected or focused file with the default editor, or writes
// paths to the chooser file and exits if --chooser-file mode is enabled.
func (m *model) openFileWithEditor() tea.Cmd {
	panel := m.getFocusedFilePanel()
	// Check if panel is empty
	if panel.Empty() {
		return nil
	}

	if variable.ChooserFile != "" {
		err := m.chooserFileWriteAndQuit(m.getSelectedOrFocusedPaths(panel))
		if err == nil {
			return nil
		}
		// Continue with preview if file is not writable
		slog.Error("Error while writing to chooser file, continuing with open via file editor", "error", err)
	}

	editor := common.Config.Editor
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}

	// Make sure there is an editor
	if editor == "" {
		if runtime.GOOS == utils.OsWindows {
			editor = "notepad"
		} else {
			editor = "nano"
		}
	}

	// Split the editor command into command and arguments
	parts := strings.Fields(editor)
	cmd := parts[0]

	//nolint:gocritic // appendAssign: intentionally creating a new slice
	args := append(parts[1:], panel.GetFocusedItem().Location)

	c := exec.Command(cmd, args...) //nolint:gosec // Editor command is intentionally user-configurable.

	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMsg{err}
	})
}

// Open directory with default editor
func (m *model) openDirectoryWithEditor() tea.Cmd {
	if variable.ChooserFile != "" {
		err := m.chooserFileWriteAndQuit(m.getFocusedFilePanel().Location)
		if err == nil {
			return nil
		}
		// Continue with preview if file is not writable
		slog.Error("Error while writing to chooser file, continuing with open via directory editor", "error", err)
	}

	editor := common.Config.DirEditor

	if editor == "" {
		switch runtime.GOOS {
		case utils.OsWindows:
			editor = "explorer"
		case utils.OsDarwin:
			editor = "open"
		default:
			editor = "vi"
		}
	}

	// Split the editor command into command and arguments
	parts := strings.Fields(editor)
	cmd := parts[0]
	//nolint:gocritic // appendAssign: intentionally creating a new slice
	args := append(parts[1:], m.getFocusedFilePanel().Location)

	c := exec.Command(cmd, args...)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		return editorFinishedMsg{err}
	})
}

// Copy file path
// TODO: This is also an IO operations, do it via tea.Cmd
func (m *model) copyPath() tea.Cmd {
	pathText := m.copyPathText()
	if pathText == "" {
		return nil
	}
	return m.copyToClipboard(pathText, "Error while copy path")
}

// copyPathText returns the path text to copy, containing all selected paths or the focused path.
func (m *model) copyPathText() string {
	panel := m.getFocusedFilePanel()

	if panel.Empty() {
		return ""
	}

	return m.getSelectedOrFocusedPaths(panel)
}

// TODO: This is also an IO operations, do it via tea.Cmd
func (m *model) copyPWD() tea.Cmd {
	panel := m.getFocusedFilePanel()
	return m.copyToClipboard(panel.Location, "Error while copy present working directory")
}

func (m *model) copyToClipboard(text string, errMsg string) tea.Cmd {
	if m.osc52Clipboard {
		// The clipboard tools can still work over ssh -X, so they run too. They have their
		// own queue so a slow or hung tool can't hold back OSC 52.
		return tea.Batch(
			m.osc52Queue.push(text, osc52CopyCmd),
			m.clipboardToolQueue.push(text, m.clipboardToolCopyCmd),
		)
	}
	if err := m.writeClipboard(text); err != nil {
		slog.Error(errMsg, "error", err)
	}
	return nil
}

// copyQueue runs one clipboard write at a time, so that an older copy can't overwrite a newer one.
// Only the latest of the copies made during a write is kept. It is only used from Update().
type copyQueue struct {
	busy    bool
	pending *string
}

func (q *copyQueue) push(text string, write func(string) tea.Cmd) tea.Cmd {
	if q.busy {
		q.pending = &text
		return nil
	}
	q.busy = true
	return write(text)
}

// done is called when a write finishes, and starts the pending one if there is any.
func (q *copyQueue) done(write func(string) tea.Cmd) tea.Cmd {
	q.busy = false
	if q.pending == nil {
		return nil
	}
	text := *q.pending
	q.pending = nil
	return q.push(text, write)
}

func osc52CopyCmd(text string) tea.Cmd {
	return tea.Sequence(tea.SetClipboard(text), func() tea.Msg {
		return osc52CopyDoneMsg{}
	})
}

func (m *model) clipboardToolCopyCmd(text string) tea.Cmd {
	return func() tea.Msg {
		if err := m.writeClipboard(text); err != nil {
			level := slog.LevelError
			if inSSHSession() {
				// Expected, there is often no clipboard tool or display on the remote host
				level = slog.LevelDebug
			}
			slog.Log(context.Background(), level, "Clipboard tool failed, text was still sent via OSC 52", "error", err)
		}
		return clipboardToolCopyDoneMsg{}
	}
}

// Over SSH, the clipboard tools on this host write to the remote clipboard (or are missing),
// so copies also go to the local terminal's clipboard via OSC 52.
func inSSHSession() bool {
	return os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CONNECTION") != ""
}

func (m *model) writeClipboard(text string) error {
	if m.clipboardWriter != nil {
		return m.clipboardWriter(text)
	}

	return clipboard.WriteAll(text)
}
