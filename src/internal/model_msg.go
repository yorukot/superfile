package internal

import (
	"context"
	"errors"
	"log/slog"

	tea "charm.land/bubbletea/v2"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/metadata"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
	"github.com/yorukot/superfile/src/internal/ui/spferror"
	"github.com/yorukot/superfile/src/internal/undo"
)

type ModelUpdateMessage interface {
	ApplyToModel(m *model) tea.Cmd
	GetReqID() int
}

type BaseMessage struct {
	reqID int
}

func (msg BaseMessage) GetReqID() int {
	return msg.reqID
}

type PasteOperationMsg struct {
	BaseMessage

	state processbar.ProcessState
	entry undo.Entry
}

func NewPasteOperationMsg(state processbar.ProcessState, entry undo.Entry, reqID int) PasteOperationMsg {
	return PasteOperationMsg{
		state: state,
		entry: entry,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg PasteOperationMsg) ApplyToModel(m *model) tea.Cmd {
	m.undoHistory.End(msg.entry)
	if (msg.state == processbar.Failed || msg.state == processbar.Successful) && m.clipboard.IsCut() {
		m.clipboard.Reset(false)
	}
	return nil
}

type CreateOperationMsg struct {
	BaseMessage

	state processbar.ProcessState
	entry undo.Entry
}

func NewCreateOperationMsg(state processbar.ProcessState, entry undo.Entry, reqID int) CreateOperationMsg {
	return CreateOperationMsg{
		state: state,
		entry: entry,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg CreateOperationMsg) ApplyToModel(m *model) tea.Cmd {
	m.undoHistory.End(msg.entry)
	return nil
}

type DeleteOperationMsg struct {
	BaseMessage

	state processbar.ProcessState
	entry undo.Entry
}

func NewDeleteOperationMsg(state processbar.ProcessState, entry undo.Entry, reqID int) DeleteOperationMsg {
	return DeleteOperationMsg{
		state: state,
		entry: entry,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg DeleteOperationMsg) ApplyToModel(m *model) tea.Cmd {
	m.undoHistory.End(msg.entry)
	// Remove selection
	m.getFocusedFilePanel().ResetSelected()
	return nil
}

type ProcessBarUpdateMsg struct {
	BaseMessage

	pMsg processbar.UpdateMsg
}

func (msg ProcessBarUpdateMsg) ApplyToModel(m *model) tea.Cmd {
	cmd, err := msg.pMsg.Apply(&m.processBarModel)
	if err != nil {
		slog.Error("Error applying processbar update", "error", err)
	}
	return processCmdToTeaCmd(cmd)
}

type RenameOperationMsg struct {
	BaseMessage

	req   renameRequest
	err   error
	entry undo.Entry
}

func NewRenameOperationMsg(req renameRequest, err error, entry undo.Entry, reqID int) RenameOperationMsg {
	return RenameOperationMsg{
		req:   req,
		err:   err,
		entry: entry,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg RenameOperationMsg) ApplyToModel(m *model) tea.Cmd {
	m.undoHistory.End(msg.entry)
	m.fileModel.UpdateFilePanelsIfNeeded(true)
	if errors.Is(msg.err, errCannotTrashReplaced) && !m.isInputOpen() {
		// Nothing changed yet. Ask before the existing file is lost, but not
		// while the next confirm key may be meant for something else.
		m.overwriteRequest = msg.req
		m.overwriteRequest.hasTrash = false
		m.notifyModel = notify.New(true, common.SameRenameWarnTitle, common.RenameTrashFailedContent,
			notify.OverwriteAction)
	} else if msg.err != nil {
		m.notifyModel = notify.New(true, "Cannot rename", msg.err.Error(), notify.NoAction)
	}
	return nil
}

type UndoOperationMsg struct {
	BaseMessage

	redo   bool
	result undo.Result
}

func NewUndoOperationMsg(redo bool, result undo.Result, reqID int) UndoOperationMsg {
	return UndoOperationMsg{
		redo:   redo,
		result: result,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg UndoOperationMsg) ApplyToModel(m *model) tea.Cmd {
	m.undoHistory.Finish(msg.redo, msg.result)
	m.fileModel.UpdateFilePanelsIfNeeded(true)
	for i := range m.fileModel.FilePanels {
		m.fileModel.FilePanels[i].UnselectMissing()
	}
	if message := msg.result.Message(); message != "" {
		title := "Cannot " + undoName(msg.redo)
		if msg.result.Done > 0 {
			title = "Could only " + undoName(msg.redo) + " a part"
		}
		m.notifyModel = notify.New(true, title, message, notify.NoAction)
	}
	return nil
}

type CompressOperationMsg struct {
	BaseMessage

	state processbar.ProcessState
	entry undo.Entry
}

func NewCompressOperationMsg(state processbar.ProcessState, entry undo.Entry, reqID int) CompressOperationMsg {
	return CompressOperationMsg{
		state: state,
		entry: entry,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg CompressOperationMsg) ApplyToModel(m *model) tea.Cmd {
	m.undoHistory.End(msg.entry)
	return nil
}

type ExtractOperationMsg struct {
	BaseMessage

	state processbar.ProcessState
	entry undo.Entry
}

func NewExtractOperationMsg(state processbar.ProcessState, entry undo.Entry, reqID int) ExtractOperationMsg {
	return ExtractOperationMsg{
		state: state,
		entry: entry,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg ExtractOperationMsg) ApplyToModel(m *model) tea.Cmd {
	m.undoHistory.End(msg.entry)
	return nil
}

type MetadataMsg struct {
	BaseMessage

	meta            metadata.Metadata
	metadataFocused bool
}

func NewMetadataMsg(meta metadata.Metadata, metadataFocused bool, reqID int) MetadataMsg {
	return MetadataMsg{
		meta:            meta,
		metadataFocused: metadataFocused,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg MetadataMsg) ApplyToModel(m *model) tea.Cmd {
	m.fileMetaData.SetMetadataCache(msg.meta, msg.metadataFocused)
	selectedItem := m.getFocusedFilePanel().GetFocusedItemPtr()
	if selectedItem == nil {
		slog.Debug("Panel empty or cursor invalid. Ignoring MetadataMsg")
		return nil
	}
	if selectedItem.Location != msg.meta.GetPath() {
		slog.Debug("MetadataMsg for older files. Ignoring",
			"currentItem", selectedItem.Location, "msgItem", msg.meta.GetPath())
		return nil
	}
	if (m.focusPanel == metadataFocus) != msg.metadataFocused {
		slog.Debug("MetadataMsg for older state. Ignoring",
			"actualFocus", m.focusPanel, "msgFocus", msg.metadataFocused)
		return nil
	}
	m.fileMetaData.SetMetadata(msg.meta, msg.metadataFocused)
	return nil
}

type NotifyModalUpdateMsg struct {
	BaseMessage

	m             notify.Model
	endsOperation bool
}

func NewNotifyModalMsg(m notify.Model, reqID int) NotifyModalUpdateMsg {
	return NotifyModalUpdateMsg{
		m: m,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

// NewOperationRefusedMsg is for a file operation that ends before it changed anything.
func NewOperationRefusedMsg(title string, err error, reqID int) NotifyModalUpdateMsg {
	msg := NewNotifyModalMsg(notify.New(true, title, err.Error(), notify.NoAction), reqID)
	msg.endsOperation = true
	return msg
}

func (msg NotifyModalUpdateMsg) ApplyToModel(m *model) tea.Cmd {
	if msg.endsOperation {
		m.undoHistory.End(undo.Entry{})
	}
	m.notifyModel = msg.m
	return nil
}

type SpfErrorModalUpdateMsg struct {
	BaseMessage

	m spferror.Model
}

func NewSpfErrorModalMsg(m spferror.Model, reqID int) SpfErrorModalUpdateMsg {
	return SpfErrorModalUpdateMsg{
		m: m,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg SpfErrorModalUpdateMsg) ApplyToModel(m *model) tea.Cmd {
	m.spfError = msg.m
	return nil
}

type DirSizeMsg struct {
	BaseMessage

	result filepanel.DirSizeResult
}

func NewDirSizeMsg(result filepanel.DirSizeResult, reqID int) DirSizeMsg {
	return DirSizeMsg{
		result: result,
		BaseMessage: BaseMessage{
			reqID: reqID,
		},
	}
}

func (msg DirSizeMsg) ApplyToModel(m *model) tea.Cmd {
	applied := false
	for i := range m.fileModel.FilePanels {
		if m.fileModel.FilePanels[i].ApplyDirSizeResult(msg.result) {
			applied = true
		}
	}
	if !applied {
		slog.Debug("DirSizeMsg for cancelled or restarted calculation. Ignoring",
			"path", msg.result.Location, "id", msg.GetReqID())
		return nil
	}
	if msg.result.Err != nil && !errors.Is(msg.result.Err, context.Canceled) {
		slog.Error("Error while calculating directory size", "path", msg.result.Location, "error", msg.result.Err)
		m.notifyModel = notify.New(true, "Cannot calculate directory size", msg.result.Err.Error(), notify.NoAction)
	}
	return nil
}
