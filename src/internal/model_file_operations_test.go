package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/pkg/utils"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/internal/ui/spferror"
	"github.com/yorukot/superfile/src/internal/undo"
)

// TODO : Add test for model initialized with multiple directories
// TODO : Add test for clipboard different variations, cut paste
// TODO : Add test for tea resizing
// TODO : Add test for quitting

func TestCopy(t *testing.T) {
	curTestDir := filepath.Join(testDir, "TestCopy")
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	file1 := filepath.Join(dir1, "file1.txt")
	t.Run("Basic Copy", func(t *testing.T) {
		utils.SetupDirectories(t, curTestDir, dir1, dir2)
		utils.SetupFiles(t, file1)
		t.Cleanup(func() {
			os.RemoveAll(curTestDir)
		})

		p := NewTestTeaProgWithEventLoop(t, defaultTestModel(dir1))

		require.Equal(t, "file1.txt",
			p.getModel().getFocusedFilePanel().GetFocusedItem().Name)
		p.SendKeyDirectly(common.Hotkeys.CopyItems[0])
		assert.False(t, p.getModel().clipboard.IsCut())
		assert.Equal(t, file1, p.getModel().clipboard.GetFirstItem())

		p.getModel().updateCurrentFilePanelDir("../dir2")
		p.SendKey(common.Hotkeys.PasteItems[0])

		assert.Eventually(t, func() bool {
			_, err := os.Lstat(filepath.Join(dir2, "file1.txt"))
			return err == nil
		}, DefaultTestTimeout, DefaultTestTick)

		assert.False(t, p.getModel().clipboard.IsCut())
		assert.Equal(t, file1, p.getModel().clipboard.GetFirstItem())

		p.SendKey(common.Hotkeys.PasteItems[0])
		assert.Eventually(t, func() bool {
			_, err := os.Lstat(filepath.Join(dir2, "file1(1).txt"))
			return err == nil
		}, DefaultTestTimeout, DefaultTestTick)
		assert.FileExists(t, filepath.Join(dir2, "file1(1).txt"))
		//TODO: Also verify if there are only 2 items in process bar
	})
}

func TestFileCreation(t *testing.T) {
	// TODO Also add directory creation test to this
	curTestDir := filepath.Join(testDir, "TestNaming")
	testParentDir := filepath.Join(curTestDir, "parentDir")
	testChildDir := filepath.Join(testParentDir, "childDir")

	utils.SetupDirectories(t, curTestDir, testParentDir, testChildDir)

	t.Cleanup(func() {
		os.RemoveAll(curTestDir)
	})

	testdata := []struct {
		name          string
		fileName      string
		expectedError bool
	}{
		{"valid name", "file.txt", false},
		{"invalid single dot", ".", true},
		{"invalid double dot", "..", true},
		{"invalid trailing slash-dot", fmt.Sprintf("test%c.", filepath.Separator), true},
		{"invalid trailing slash-dot-dot", fmt.Sprintf("test%c..", filepath.Separator), true},
		{"valid name with trailing .", "abc.", false},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := defaultTestModel(testChildDir)
			p := NewTestTeaProgWithEventLoop(t, m)
			p.SendKey(common.Hotkeys.FilePanelItemCreate[0])

			require.Eventually(t, func() bool {
				return m.typingModal.open
			}, DefaultTestTimeout, DefaultTestTick, "Typing modal never opened")

			p.SendKey(tt.fileName)
			p.SendKey(common.Hotkeys.ConfirmTyping[0])

			require.Eventually(t, func() bool {
				return !m.typingModal.open
			}, DefaultTestTimeout, DefaultTestTick, "Typing modal never closed")

			if tt.expectedError {
				require.Eventually(t, func() bool {
					return m.spfError.IsOpen()
				}, DefaultTestTimeout, DefaultTestTick, "SPF error modal never opened for input: %q", tt.fileName)

				p.SendKey(common.Hotkeys.Quit[0])
				require.Eventually(t, func() bool {
					return !m.spfError.IsOpen()
				}, DefaultTestTimeout, DefaultTestTick, "SPF error modal never closed")
				return
			}

			targetFile := filepath.Join(testChildDir, tt.fileName)
			assert.Eventually(t, func() bool {
				_, err := os.Lstat(targetFile)
				return err == nil
			}, DefaultTestTimeout, DefaultTestTick, "Target file did not get created : %q", targetFile)
			assert.False(t, m.spfError.IsOpen(), "Unexpected SPF error for input: %q", tt.fileName)
		})
	}

	// This is to verify that even if m.typingModal.location is changed while the command is being executed
	// the create still works for older location set in typingModal
	t.Run("create request snapshots destination", func(t *testing.T) {
		originalLocation := t.TempDir()
		changedLocation := t.TempDir()
		m := defaultTestModel(originalLocation)
		m.panelCreateNewFile()
		m.typingModal.textInput.SetValue("captured.txt")

		cmd := m.getCreateCmd()
		require.NotNil(t, cmd)
		assert.False(t, m.typingModal.open)

		m.typingModal.location = changedLocation
		msg := cmd()
		require.IsType(t, CreateOperationMsg{}, msg)

		assert.FileExists(t, filepath.Join(originalLocation, "captured.txt"))
		assert.NoFileExists(t, filepath.Join(changedLocation, "captured.txt"))
	})
}

func TestFileRename(t *testing.T) {
	curTestDir := t.TempDir()
	file1 := filepath.Join(curTestDir, "file1.txt")
	file2 := filepath.Join(curTestDir, "file2.txt")
	file3 := filepath.Join(curTestDir, "file3.txt")

	utils.SetupFilesWithData(t, []byte("f1"), file1)
	utils.SetupFilesWithData(t, []byte("f2"), file2)
	utils.SetupFilesWithData(t, []byte("f3"), file3)

	file1New := filepath.Join(curTestDir, "file1_new.txt")

	t.Run("Basic rename", func(t *testing.T) {
		m := defaultTestModel(curTestDir)
		p := NewTestTeaProgWithEventLoop(t, m)
		setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file1)

		p.SendKey(common.Hotkeys.FilePanelItemRename[0])
		p.SendKey("_new")
		p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Eventually(t, func() bool {
			_, err1 := os.Stat(file1)
			_, err1New := os.Stat(file1New)
			return err1New == nil && os.IsNotExist(err1)
		}, DefaultTestTimeout, DefaultTestTick, "File never got renamed")
	})

	t.Run("Rename confirmation for same name", func(t *testing.T) {
		actualTest := func(doRename bool) {
			m := defaultTestModel(curTestDir)
			m.hasTrash = false
			p := NewTestTeaProgWithEventLoop(t, m)
			setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file3)

			p.SendKey(common.Hotkeys.FilePanelItemRename[0])
			p.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
			p.SendKey("2")
			p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})

			require.Eventually(t, func() bool {
				return m.notifyModel.IsOpen()
			}, DefaultTestTimeout, DefaultTestTick,
				"Notify modal never opened, renaming text : %v", m.getFocusedFilePanel().Rename.Value())

			assert.Equal(t, notify.New(true,
				common.SameRenameWarnTitle,
				common.SameRenameWarnContent,
				notify.RenameAction), m.notifyModel, "Notify model should be as expected")

			if doRename {
				p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
			} else {
				p.SendKey(common.Hotkeys.CancelTyping[0])
			}

			assert.Eventually(t, func() bool {
				_, err2 := os.Stat(file2)
				_, err3 := os.Stat(file3)
				f2Data, err := os.ReadFile(file2)
				require.NoError(t, err)
				if doRename {
					// f3 should be gone. f2 should have content of f3
					return os.IsNotExist(err3) && err2 == nil &&
						string(f2Data) == "f3"
				}
				return err2 == nil && err3 == nil
			}, DefaultTestTimeout, DefaultTestTick,
				"Rename could not be done/not done appropriately")
		}

		actualTest(false)
		actualTest(true)
	})
}

func isTrashed(fileAbsPath string) bool {
	fileName := filepath.Base(fileAbsPath)
	switch runtime.GOOS {
	case utils.OsDarwin:
		_, err := os.Stat(filepath.Join(variable.DarwinTrashDirectory, fileName))
		return err == nil
	case utils.OsLinux:
		entries, err := os.ReadDir(variable.LinuxTrashDirectoryInfo)
		if err != nil {
			return false
		}

		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}

			data, err := os.ReadFile(filepath.Join(variable.LinuxTrashDirectoryInfo, entry.Name()))
			if err != nil {
				continue
			}

			for _, line := range strings.Split(string(data), "\n") {
				if line == "Path="+fileAbsPath {
					return true
				}
			}
		}
		return false
	default:
		return false
	}
}

func TestFileDelete(t *testing.T) {
	if runtime.GOOS == utils.OsWindows {
		t.Skip("Skipping for windows")
	}
	curTestDir := t.TempDir()
	file1 := filepath.Join(curTestDir, "file1.txt")
	file2 := filepath.Join(curTestDir, "file2.txt")

	utils.SetupFilesWithData(t, []byte("f1"), file1)
	utils.SetupFilesWithData(t, []byte("f2"), file2)

	testdata := []struct {
		name            string
		filePath        string
		permanentDelete bool
	}{
		{
			name:            "Move to trash",
			filePath:        file1,
			permanentDelete: false,
		},
		{
			name:            "Permanently delete",
			filePath:        file2,
			permanentDelete: true,
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := defaultTestModel(curTestDir)
			m.hasTrash = common.InitTrash()
			p := NewTestTeaProgWithEventLoop(t, m)
			setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), tt.filePath)
			if tt.permanentDelete {
				p.SendKey(common.Hotkeys.PermanentlyDeleteItems[0])
			} else {
				p.SendKey(common.Hotkeys.DeleteItems[0])
			}
			assert.Eventually(t, m.notifyModel.IsOpen, DefaultTestTimeout,
				DefaultTestTick, "Notify model never opened")
			expectedTitle := common.TrashWarnTitle
			expectedAction := notify.DeleteAction
			if tt.permanentDelete {
				expectedTitle = common.PermanentDeleteWarnTitle
				expectedAction = notify.PermanentDeleteAction
			}
			assert.Equal(t, expectedTitle, m.notifyModel.GetTitle())
			assert.Equal(t, expectedAction, m.notifyModel.GetConfirmAction())

			p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})

			assert.Eventually(t, func() bool {
				_, err := os.Stat(tt.filePath)
				return err != nil && os.IsNotExist(err)
			}, DefaultTestTimeout, DefaultTestTick, "File never removed from original location")

			// Window's trash is not flexible enough for the check.
			// Sorry windows
			if runtime.GOOS == utils.OsDarwin || runtime.GOOS == utils.OsLinux {
				assert.Equal(t, tt.permanentDelete, !isTrashed(tt.filePath),
					"Existence in trash status should be expected only of not permanently deleted")
			}
		})
	}
}

// runOperation runs the command of a file operation and applies its result.
func runOperation(t *testing.T, m *model, cmd tea.Cmd) {
	t.Helper()
	require.NotNil(t, cmd)
	TeaUpdate(m, cmd())
}

// undoTestDir returns a folder with a name that is unique in the real Trash of macOS.
func undoTestDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), fmt.Sprintf("spf-undo-%d", time.Now().UnixNano()))
	utils.SetupDirectories(t, dir)
	return dir
}

func skipIfTrashHidesPaths(t *testing.T, m *model) {
	t.Helper()
	if !m.hasTrash || runtime.GOOS == utils.OsWindows {
		t.Skip("no trash that tells where its items are")
	}
}

func skipIfNoReadOnlyFolders(t *testing.T) {
	t.Helper()
	if runtime.GOOS == utils.OsWindows || os.Getuid() == 0 {
		t.Skip("folders cannot be made read-only here")
	}
}

func pressKey(m *model, key string) tea.Cmd {
	if key == "enter" {
		return m.handleKeyInput(tea.KeyPressMsg{Code: tea.KeyEnter})
	}
	return m.handleKeyInput(utils.TeaRuneKeyMsg(key))
}

func TestUndoRename(t *testing.T) {
	setup := func(t *testing.T) (*model, string, string) {
		t.Helper()
		dir := undoTestDir(t)
		a, b := filepath.Join(dir, "a"), filepath.Join(dir, filepath.Base(dir)+"-b")
		utils.SetupFilesWithData(t, []byte("A"), a)
		return defaultTestModel(dir), a, b
	}
	rename := func(t *testing.T, m *model, a, b string) {
		t.Helper()
		TeaUpdate(m, nil)
		setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), a)
		m.panelItemRename()
		m.getFocusedFilePanel().Rename.SetValue(filepath.Base(b))
		runOperation(t, m, pressKey(m, "enter"))
		if m.notifyModel.GetConfirmAction() == notify.RenameAction && m.notifyModel.IsOpen() {
			runOperation(t, m, pressKey(m, "enter"))
		}
	}

	t.Run("Undo and redo with the keys", func(t *testing.T) {
		m, a, b := setup(t)
		rename(t, m, a, b)
		require.NoFileExists(t, a)
		runOperation(t, m, pressKey(m, common.Hotkeys.Undo[0]))
		requireContent(t, a, "A")
		require.NoFileExists(t, b)
		assert.NotEqual(t, -1, m.getFocusedFilePanel().FindElementIndexByLocation(a), "panel is refreshed")
		runOperation(t, m, pressKey(m, common.Hotkeys.Redo[0]))
		requireContent(t, b, "A")
		assert.False(t, m.notifyModel.IsOpen())
	})

	t.Run("Same name records nothing", func(t *testing.T) {
		m, a, _ := setup(t)
		m.panelItemRename()
		assert.Nil(t, m.confirmRename(false))
		assert.FileExists(t, a)
		assert.Nil(t, m.getUndoCmd(false))
	})

	t.Run("Replaced file comes back from the trash", func(t *testing.T) {
		m, a, b := setup(t)
		skipIfTrashHidesPaths(t, m)
		utils.SetupFilesWithData(t, []byte("B"), b)
		rename(t, m, a, b)
		requireContent(t, b, "A")
		assert.Equal(t, common.SameRenameTrashWarnContent, m.notifyModel.GetContent())

		runOperation(t, m, m.getUndoCmd(false))
		requireContent(t, a, "A")
		requireContent(t, b, "B")
		runOperation(t, m, m.getUndoCmd(true))
		requireContent(t, b, "A")
		assert.NoFileExists(t, a)
		runOperation(t, m, m.getUndoCmd(false))
		requireContent(t, a, "A")
		requireContent(t, b, "B")
		assert.False(t, m.notifyModel.IsOpen())
	})

	t.Run("Replaced file is gone without trash", func(t *testing.T) {
		m, a, b := setup(t)
		m.hasTrash = false
		utils.SetupFilesWithData(t, []byte("B"), b)
		rename(t, m, a, b)
		requireContent(t, b, "A")
		assert.Equal(t, common.SameRenameWarnContent, m.notifyModel.GetContent())

		runOperation(t, m, m.getUndoCmd(false))
		requireContent(t, a, "A")
		assert.True(t, m.notifyModel.IsOpen())
		assert.Contains(t, m.notifyModel.GetContent(), filepath.Base(b)+" was replaced and is gone")
	})

	t.Run("Asks again if the replaced file cannot be trashed", func(t *testing.T) {
		m, a, b := setup(t)
		utils.SetupFilesWithData(t, []byte("B"), b)
		skipIfNoReadOnlyFolders(t)
		if !canTrashReplaced(a, b, m.hasTrash) {
			t.Skip("no trash")
		}
		dir := filepath.Dir(b)
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		renameWithoutTrash := func() {
			t.Helper()
			require.NoError(t, os.Chmod(dir, 0o500))
			rename(t, m, a, b)
			require.NoError(t, os.Chmod(dir, 0o700))
			requireContent(t, a, "A")
			requireContent(t, b, "B")
			require.True(t, m.notifyModel.IsOpen())
			require.Equal(t, notify.OverwriteAction, m.notifyModel.GetConfirmAction())
			require.Equal(t, common.RenameTrashFailedContent, m.notifyModel.GetContent())
		}

		renameWithoutTrash()
		require.Nil(t, pressKey(m, common.Hotkeys.CancelTyping[0]))
		requireContent(t, b, "B")
		require.Nil(t, m.getUndoCmd(false), "nothing is recorded")
		m.notifyModel.Close()

		renameWithoutTrash()
		runOperation(t, m, pressKey(m, "enter"))
		requireContent(t, b, "A")
		require.NoFileExists(t, a)
		runOperation(t, m, m.getUndoCmd(false))
		requireContent(t, a, "A")
		assert.Contains(t, m.notifyModel.GetContent(), "was replaced and is gone")
	})

	for name, open := range map[string]func(m *model){
		"dialog":       func(m *model) { m.notifyModel = notify.New(true, "", "", notify.DeleteAction) },
		"typing modal": func(m *model) { m.panelCreateNewFile() },
		"rename input": func(m *model) { m.panelItemRename() },
		"search bar":   func(m *model) { m.searchBarFocus() },
		"error dialog": func(m *model) { m.spfError = spferror.New(true, "", "", nil) },
	} {
		t.Run("Does not ask to overwrite over an open "+name, func(t *testing.T) {
			m, a, b := setup(t)
			TeaUpdate(m, nil)
			open(m)
			m.undoHistory.Begin()
			TeaUpdate(m, NewRenameOperationMsg(renameRequest{oldPath: a, newPath: b, replace: true},
				fmt.Errorf("%w: no space", errCannotTrashReplaced), undo.Entry{}, 0))
			assert.True(t, m.notifyModel.IsOpen())
			assert.Equal(t, notify.NoAction, m.notifyModel.GetConfirmAction(), "confirming does nothing")
			assert.Contains(t, m.notifyModel.GetContent(), "could not be moved to the trash can: no space")
		})
	}

	t.Run("Rename that fails after the trash says where the file is", func(t *testing.T) {
		m, a, b := setup(t)
		skipIfNoReadOnlyFolders(t)
		target := filepath.Join(filepath.Dir(a), "target", filepath.Base(b))
		utils.SetupDirectories(t, filepath.Dir(target))
		utils.SetupFilesWithData(t, []byte("B"), target)
		if !canTrashReplaced(a, target, m.hasTrash) {
			t.Skip("no trash")
		}
		require.NoError(t, os.Chmod(filepath.Dir(a), 0o500))
		t.Cleanup(func() { _ = os.Chmod(filepath.Dir(a), 0o700) })
		m.undoHistory.Begin()
		var entry undo.Entry
		err := renameItem(renameRequest{oldPath: a, newPath: target, replace: true, hasTrash: true}, &entry)
		require.ErrorContains(t, err, "The existing file is in the trash can now")
		assert.NotContains(t, err.Error(), "restores", "undo cannot restore it on Windows")
		requireContent(t, a, "A")
		m.undoHistory.End(entry)
		runOperation(t, m, m.getUndoCmd(false))
		requireContent(t, target, "B")
	})

	t.Run("Two names of the same file record nothing", func(t *testing.T) {
		m, a, b := setup(t)
		if err := os.Link(a, b); err != nil {
			t.Skip("no hard links:", err)
		}
		rename(t, m, a, b)
		requireContent(t, b, "A")
		if _, err := os.Lstat(a); err != nil {
			t.Skip("this system removes the old name")
		}
		assert.Nil(t, m.getUndoCmd(false))
	})

	t.Run("A file that appears without a warning is not replaced", func(t *testing.T) {
		m, a, b := setup(t)
		utils.SetupFilesWithData(t, []byte("B"), b)
		m.panelItemRename()
		m.getFocusedFilePanel().Rename.SetValue(filepath.Base(b))
		setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), a)
		runOperation(t, m, m.confirmRename(false))
		requireContent(t, a, "A")
		requireContent(t, b, "B")
		assert.True(t, m.notifyModel.IsOpen())
	})
}

func TestUndoPaste(t *testing.T) {
	setup := func(t *testing.T, cut bool) (*model, string, string) {
		t.Helper()
		dir := undoTestDir(t)
		src := filepath.Join(dir, "src", filepath.Base(dir)+".txt")
		dst := filepath.Join(dir, "dst")
		utils.SetupDirectories(t, filepath.Dir(src), dst)
		utils.SetupFilesWithData(t, []byte("new"), src)
		m := defaultTestModel(dst)
		m.clipboard.Reset(cut)
		m.clipboard.Add(src)
		return m, src, dst
	}

	t.Run("Cut next to a file with the same name", func(t *testing.T) {
		m, src, dst := setup(t, true)
		existing := filepath.Join(dst, filepath.Base(src))
		pasted := filepath.Join(dst, filepath.Base(filepath.Dir(dst))+"(1).txt")
		utils.SetupFilesWithData(t, []byte("old"), existing)
		runOperation(t, m, m.getPasteItemCmd())
		requireContent(t, pasted, "new")

		runOperation(t, m, m.getUndoCmd(false))
		requireContent(t, src, "new")
		requireContent(t, existing, "old")
		assert.NoFileExists(t, pasted)
		runOperation(t, m, m.getUndoCmd(true))
		requireContent(t, pasted, "new")
		assert.NoFileExists(t, src)
	})

	t.Run("Copy", func(t *testing.T) {
		m, src, dst := setup(t, false)
		pasted, kept := filepath.Join(dst, filepath.Base(src)), filepath.Join(dst, "kept")
		utils.SetupFiles(t, kept)
		runOperation(t, m, m.getPasteItemCmd())
		if m.hasTrash {
			m.getFocusedFilePanel().SetSelectedAll([]string{pasted, kept})
			runOperation(t, m, m.getUndoCmd(false))
			assert.NoFileExists(t, pasted)
			assert.Equal(t, []string{kept}, m.getFocusedFilePanel().GetSelectedLocations())
		}
		requireContent(t, src, "new")
		skipIfTrashHidesPaths(t, m)
		runOperation(t, m, m.getUndoCmd(true))
		requireContent(t, pasted, "new")
	})

	t.Run("Copy that failed halfway", func(t *testing.T) {
		m, src, dst := setup(t, false)
		skipIfTrashHidesPaths(t, m)
		if os.Getuid() == 0 {
			t.Skip("root can read every file")
		}
		folder := filepath.Join(filepath.Dir(src), filepath.Base(src)+"-dir")
		utils.SetupDirectories(t, folder)
		utils.SetupFiles(t, filepath.Join(folder, "1"), filepath.Join(folder, "2"))
		require.NoError(t, os.Chmod(filepath.Join(folder, "2"), 0))
		m.clipboard.SetItems([]string{folder})
		runOperation(t, m, m.getPasteItemCmd())
		require.True(t, m.spfError.IsOpen())
		partial := filepath.Join(dst, filepath.Base(folder))
		require.FileExists(t, filepath.Join(partial, "1"))
		runOperation(t, m, pressKey(m, common.Hotkeys.Quit[0]))

		runOperation(t, m, m.getUndoCmd(false))
		assert.NoDirExists(t, partial)
		assert.FileExists(t, filepath.Join(folder, "1"))
	})

	t.Run("Refused paste does not block undo", func(t *testing.T) {
		m, src, _ := setup(t, true)
		require.NoError(t, m.updateCurrentFilePanelDir(filepath.Dir(src)))
		runOperation(t, m, m.getPasteItemCmd())
		require.True(t, m.notifyModel.IsOpen())
		assert.Nil(t, m.getUndoCmd(false))
		assert.Equal(t, "there is nothing left", m.notifyModel.GetContent())
	})
}

func TestRecordPartlyFailedCut(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "a")
	var entry undo.Entry
	recordPaste(&entry, "a", dst, true, os.ErrPermission)
	result := entry.Run()
	assert.Empty(t, result.Message(), "nothing arrived")

	utils.SetupFiles(t, dst)
	recordPaste(&entry, "a", dst, true, os.ErrPermission)
	result = entry.Run()
	assert.Contains(t, result.Message(), "only partly moved")
	assert.FileExists(t, dst)
}

func TestUndoCreate(t *testing.T) {
	dir := undoTestDir(t)
	top := filepath.Join(dir, filepath.Base(dir)+"-x")
	created := filepath.Join(top, "y", "new.txt")
	m := defaultTestModel(dir)
	skipIfTrashHidesPaths(t, m)
	create := func(name string) {
		m.panelCreateNewFile()
		m.typingModal.textInput.SetValue(name)
		runOperation(t, m, m.getCreateCmd())
	}

	create(filepath.Join(filepath.Base(top), "y", "new.txt"))
	require.FileExists(t, created)
	create(filepath.Base(top) + string(filepath.Separator)) // Exists already, so there is nothing to undo
	runOperation(t, m, m.getUndoCmd(false))
	assert.NoDirExists(t, top)
	runOperation(t, m, m.getUndoCmd(true))
	assert.FileExists(t, created)

	folder := filepath.Join(dir, filepath.Base(dir)+"-folder")
	create(filepath.Base(folder) + string(filepath.Separator))
	require.NoError(t, m.updateCurrentFilePanelDir(folder))
	m.clipboard.Reset(false)
	m.clipboard.Add(created)
	runOperation(t, m, m.getPasteItemCmd())
	require.FileExists(t, filepath.Join(folder, "new.txt"))
	runOperation(t, m, m.getUndoCmd(false))
	runOperation(t, m, m.getUndoCmd(false))
	assert.NoDirExists(t, folder)
	assert.False(t, m.notifyModel.IsOpen(), "undone operations do not count as changes")
}

func TestUndoDelete(t *testing.T) {
	setup := func(t *testing.T) (*model, string) {
		t.Helper()
		dir := undoTestDir(t)
		file := filepath.Join(dir, filepath.Base(dir)+".txt")
		utils.SetupFilesWithData(t, []byte("A"), file)
		return defaultTestModel(dir), file
	}

	t.Run("From the trash", func(t *testing.T) {
		m, file := setup(t)
		if !m.hasTrash {
			t.Skip("no trash")
		}
		runOperation(t, m, m.getDeleteCmd(false))
		require.NoFileExists(t, file)
		runOperation(t, m, m.getUndoCmd(false))
		if runtime.GOOS == utils.OsWindows {
			assert.Contains(t, m.notifyModel.GetContent(), "Your system can")
			assert.Nil(t, m.getUndoCmd(true))
			return
		}
		requireContent(t, file, "A")
		runOperation(t, m, m.getUndoCmd(true))
		assert.NoFileExists(t, file)
		runOperation(t, m, m.getUndoCmd(false))
		requireContent(t, file, "A")
	})

	t.Run("Permanent delete says so before an older entry is undone", func(t *testing.T) {
		m, file := setup(t)
		older, renamed := file+"-older", file+"-renamed"
		utils.SetupFiles(t, older)
		m.undoHistory.Begin()
		var entry undo.Entry
		require.NoError(t, renameItem(renameRequest{oldPath: older, newPath: renamed}, &entry))
		m.undoHistory.End(entry)
		setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file)
		runOperation(t, m, m.getDeleteCmd(true))
		require.NoFileExists(t, file)

		runOperation(t, m, m.getUndoCmd(false))
		assert.Equal(t, undo.PermanentlyDeleted, m.notifyModel.GetContent())
		assert.FileExists(t, renamed)
		runOperation(t, m, m.getUndoCmd(false))
		assert.FileExists(t, older)
	})
}

func TestUndoCompressAndExtract(t *testing.T) {
	dir := undoTestDir(t)
	file := filepath.Join(dir, filepath.Base(dir)+".txt")
	archive, extracted := filepath.Join(dir, filepath.Base(dir)+".zip"), filepath.Join(dir, filepath.Base(dir))
	utils.SetupFiles(t, file)
	m := defaultTestModel(dir)
	skipIfTrashHidesPaths(t, m)

	runOperation(t, m, m.getCompressSelectedFilesCmd())
	require.FileExists(t, archive)
	setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), archive)
	runOperation(t, m, m.getExtractFileCmd())
	require.DirExists(t, extracted)

	runOperation(t, m, m.getUndoCmd(false))
	assert.NoDirExists(t, extracted)
	assert.FileExists(t, archive)
	runOperation(t, m, m.getUndoCmd(false))
	assert.NoFileExists(t, archive)
	assert.FileExists(t, file)
}

func TestUndoDuringFileOperation(t *testing.T) {
	dir := undoTestDir(t)
	file := filepath.Join(dir, filepath.Base(dir)+".txt")
	utils.SetupFiles(t, file)
	m := defaultTestModel(dir)

	deleteCmd := m.getDeleteCmd(true)
	assert.Nil(t, pressKey(m, common.Hotkeys.Undo[0]))
	assert.True(t, m.notifyModel.IsOpen())
	assert.Contains(t, m.notifyModel.GetContent(), "still running")
	m.notifyModel.Close()
	runOperation(t, m, deleteCmd)
	assert.NotNil(t, pressKey(m, common.Hotkeys.Undo[0]))
}

func TestUndoKeyKeepsOlderMeaning(t *testing.T) {
	key, original := common.Hotkeys.Undo[0], common.Hotkeys.CopyPWD
	t.Cleanup(func() { common.Hotkeys.CopyPWD = original })
	common.Hotkeys.CopyPWD = []string{key}

	m := defaultTestModel(t.TempDir())
	copied := ""
	m.clipboardWriter = func(text string) error {
		copied = text
		return nil
	}
	assert.Nil(t, pressKey(m, key))
	assert.NotEmpty(t, copied)
	assert.False(t, m.notifyModel.IsOpen())
}

func TestUndoKeysAreUnique(t *testing.T) {
	for _, file := range []string{"hotkeys.toml", "vimHotkeys.toml"} {
		var hotkeys common.HotkeysType
		path := filepath.Join("..", "superfile_config", file)
		require.NoError(t, utils.LoadTomlFile(path, "", &hotkeys, false, false))
		uses := map[string]int{}
		value := reflect.ValueOf(hotkeys)
		for i := range value.NumField() {
			keys, ok := value.Field(i).Interface().([]string)
			require.True(t, ok)
			for _, key := range keys {
				uses[key]++
			}
		}
		assert.Equal(t, 1, uses[hotkeys.Undo[0]], file)
		assert.Equal(t, 1, uses[hotkeys.Redo[0]], file)
	}
}
