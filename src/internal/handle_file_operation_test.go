package internal

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/pkg/utils"

	"github.com/yorukot/superfile/src/internal/ui/filepanel"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

func TestCopyPath(t *testing.T) {
	curTestDir := t.TempDir()
	dir1 := filepath.Join(curTestDir, "dir1")
	file1 := filepath.Join(curTestDir, "file1.txt")
	file2 := filepath.Join(curTestDir, "file2.txt")

	utils.SetupDirectories(t, curTestDir, dir1)
	utils.SetupFiles(t, file1, file2)

	var copiedText string
	captureClipboard := func(m *model) {
		m.osc52Clipboard = false
		m.clipboardWriter = func(text string) error {
			copiedText = text
			return nil
		}
	}

	t.Run("Browser Mode Copy Focused Item Path", func(t *testing.T) {
		copiedText = ""
		m := defaultTestModel(curTestDir)
		captureClipboard(m)
		setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file1)

		TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.CopyPath[0]))

		assert.Equal(t, file1, copiedText)
	})

	t.Run("Select Mode Copy Selected Item Paths", func(t *testing.T) {
		copiedText = ""
		m := defaultTestModel(curTestDir)
		captureClipboard(m)
		panel := m.getFocusedFilePanel()
		panel.ChangeFilePanelMode()
		panel.SetSelected(file2)
		panel.SetSelected(file1)
		setFilePanelSelectedItemByLocation(t, panel, dir1)

		TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.CopyPath[0]))

		assert.Equal(t, strings.Join([]string{file1, file2}, "\n"), copiedText)
	})

	t.Run("Select Mode Without Selection Copies Focused Item Path", func(t *testing.T) {
		copiedText = ""
		m := defaultTestModel(curTestDir)
		captureClipboard(m)
		panel := m.getFocusedFilePanel()
		panel.ChangeFilePanelMode()
		setFilePanelSelectedItemByLocation(t, panel, file2)

		TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.CopyPath[0]))

		assert.Equal(t, file2, copiedText)
	})

	t.Run("Empty Panel Does Not Copy", func(t *testing.T) {
		copiedText = ""
		m := defaultTestModel(t.TempDir())
		captureClipboard(m)

		TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.CopyPath[0]))

		assert.Empty(t, copiedText)
	})

	for _, tt := range []struct {
		name   string
		hotkey string
		want   string
	}{
		{"OSC 52 Copies Path Through The Terminal", common.Hotkeys.CopyPath[0], file1},
		{"OSC 52 Copies PWD Through The Terminal", common.Hotkeys.CopyPWD[0], curTestDir},
	} {
		t.Run(tt.name, func(t *testing.T) {
			copiedText = ""
			m := defaultTestModel(curTestDir)
			captureClipboard(m)
			m.osc52Clipboard = true
			setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file1)

			cmd := TeaUpdate(m, utils.TeaRuneKeyMsg(tt.hotkey))

			assert.Empty(t, copiedText, "clipboard tools run in their own command")
			assert.Contains(t, runCmd(cmd), tea.SetClipboard(tt.want)())
			assert.Equal(t, tt.want, copiedText, "clipboard tools still run, for ssh -X")
		})
	}

	t.Run("OSC 52 Keeps The Order Of Consecutive Copies", func(t *testing.T) {
		m := defaultTestModel(curTestDir)
		m.osc52Clipboard = true
		var toolCopies []string
		m.clipboardWriter = func(text string) error {
			toolCopies = append(toolCopies, text)
			return errors.New("no display")
		}
		setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file1)

		first := TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.CopyPWD[0]))
		// Both are made while the first copy is still running, so only the last one is kept
		assert.Nil(t, TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.CopyPWD[0])))
		assert.Nil(t, TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.CopyPath[0])))

		msgs := runCmd(first)
		assert.Contains(t, msgs, tea.SetClipboard(curTestDir)())
		assert.Equal(t, []string{curTestDir}, toolCopies)

		// The clipboard tool has not reported back yet, OSC 52 must not wait for it
		assert.Contains(t, runCmd(TeaUpdate(m, osc52CopyDoneMsg{})), tea.SetClipboard(file1)())
		assert.Equal(t, []string{curTestDir}, toolCopies)

		runCmd(TeaUpdate(m, clipboardToolCopyDoneMsg{}))
		assert.Equal(t, []string{curTestDir, file1}, toolCopies)

		assert.Nil(t, TeaUpdate(m, osc52CopyDoneMsg{}))
		assert.Nil(t, TeaUpdate(m, clipboardToolCopyDoneMsg{}))
		assert.NotNil(t, TeaUpdate(m, utils.TeaRuneKeyMsg(common.Hotkeys.CopyPath[0])))
	})
}

// runCmd runs cmd, and every command batched or sequenced in it, and returns their messages.
func runCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	// The type of tea.Sequence's message is not exported
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice || v.Type().Elem() != reflect.TypeFor[tea.Cmd]() {
		return []tea.Msg{msg}
	}
	var msgs []tea.Msg
	for i := range v.Len() {
		nested, _ := v.Index(i).Interface().(tea.Cmd)
		msgs = append(msgs, runCmd(nested)...)
	}
	return msgs
}

func TestOSC52ClipboardConfig(t *testing.T) {
	t.Setenv("SSH_TTY", "")
	t.Setenv("SSH_CONNECTION", "")
	original := common.Config.OSC52Clipboard
	t.Cleanup(func() { common.Config.OSC52Clipboard = original })

	common.Config.OSC52Clipboard = false
	assert.False(t, defaultTestModel(t.TempDir()).osc52Clipboard)

	common.Config.OSC52Clipboard = true
	assert.True(t, defaultTestModel(t.TempDir()).osc52Clipboard)
}

func TestInSSHSession(t *testing.T) {
	t.Setenv("SSH_TTY", "")
	t.Setenv("SSH_CONNECTION", "")
	assert.False(t, inSSHSession())

	t.Setenv("SSH_CONNECTION", "10.0.0.1 51000 10.0.0.2 22")
	assert.True(t, inSSHSession())

	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_TTY", "/dev/pts/0")
	assert.True(t, inSSHSession())
}

func TestCompressSelectedFiles(t *testing.T) {
	curTestDir := t.TempDir()
	dir1 := filepath.Join(curTestDir, "dir1")
	dir2 := filepath.Join(curTestDir, "dir2")
	file1 := filepath.Join(curTestDir, "file1.txt")
	file2 := filepath.Join(dir1, "file2.txt")

	utils.SetupDirectories(t, curTestDir, dir1, dir2)
	utils.SetupFiles(t, file1, file2)

	// Note this is to validate the end to end user interface, not to extensively validate
	// that compress works as expected. For that, we have TestZipSources

	// Need to test that
	// 1 - Compress single file (Browser Mode)
	// 2 - Compress Single directory with files (Browser Mode)
	// 3 - Compress single file where cursor is pointed when nothing is selected (Select Mode)
	// 4 - Compress single selected file in Select Mode where cursor points to different file
	// 5 - Compress multiple selected files and directories
	// 6 - Pressing compress hotkey on empty panel doesn't do anything or crashes on both browser/select mode

	// Copied from CopyTest. TODO - work on it.

	testdata := []struct {
		name             string
		startDir         string
		cursor           int
		selectMode       bool
		selectedElem     []string
		expectedZipName  string
		extractedDirName string
		// Relative to extractedDir
		expectedFilesAfterExtract []string
	}{
		{
			name:                      "Single File Compress",
			startDir:                  curTestDir,
			cursor:                    2,
			selectMode:                false,
			selectedElem:              nil,
			expectedZipName:           "file1.zip",
			extractedDirName:          "file1",
			expectedFilesAfterExtract: []string{"file1.txt"},
		},
		{
			name:                      "Single Directory Compress",
			startDir:                  curTestDir,
			cursor:                    0,
			selectMode:                false,
			selectedElem:              nil,
			expectedZipName:           "dir1.zip",
			extractedDirName:          "dir1(1)",
			expectedFilesAfterExtract: []string{filepath.Join("dir1", "file2.txt")},
		},
		{
			name:                      "Single File Compress with select mode without selection",
			startDir:                  curTestDir,
			cursor:                    2,
			selectMode:                true,
			selectedElem:              []string{},
			expectedZipName:           "file1.zip",
			extractedDirName:          "file1",
			expectedFilesAfterExtract: []string{"file1.txt"},
		},
		{
			name:                      "Single File Compress with select mode with different cursor and selection",
			startDir:                  curTestDir,
			cursor:                    0, // points to dir1
			selectMode:                true,
			selectedElem:              []string{file1},
			expectedZipName:           "file1.zip",
			extractedDirName:          "file1",
			expectedFilesAfterExtract: []string{"file1.txt"},
		},
		{
			name:                      "Multi file compression",
			startDir:                  curTestDir,
			cursor:                    0, // points to dir1
			selectMode:                true,
			selectedElem:              []string{dir2, dir1, file1},
			expectedZipName:           "dir2.zip",
			extractedDirName:          "dir2(1)",
			expectedFilesAfterExtract: []string{"dir2", filepath.Join("dir1", "file2.txt"), "file1.txt"},
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := defaultTestModel(tt.startDir)
			p := NewTestTeaProgWithEventLoop(t, m)
			require.Greater(t, m.getFocusedFilePanel().ElemCount(), tt.cursor)
			// Update cursor
			for range tt.cursor {
				m.getFocusedFilePanel().ListDown()
			}

			require.Equal(t, filepanel.BrowserMode, m.getFocusedFilePanel().PanelMode)
			if tt.selectMode {
				m.getFocusedFilePanel().ChangeFilePanelMode()
				m.getFocusedFilePanel().SetSelectedAll(tt.selectedElem)
			}

			p.SendKey(common.Hotkeys.CompressFile[0])

			// This is a bit of an indirect validation, but there aren't many ways.
			// We many add a process type later, and ensure that a process of
			// type compress was done
			ensureOneProcessDone(t, m)
			zipFile := filepath.Join(tt.startDir, tt.expectedZipName)
			require.FileExists(t, zipFile, "Expected zip file does not exist after compression")

			setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), zipFile)

			selectedItemLocation := m.getFocusedFilePanel().GetFocusedItem().Location
			assert.Equal(t, zipFile, selectedItemLocation)
			// Ensure we are extracting the zip file, not a directory
			fileInfo, err := os.Stat(selectedItemLocation)
			require.NoError(t, err, "Failed to stat panel location before extraction")
			require.False(t, fileInfo.IsDir(),
				"Panel location for extraction is a directory, expected a zip file: %s", selectedItemLocation)

			p.SendKey(common.Hotkeys.ExtractFile[0])
			// File extraction is supposedly async. So function's return doesn't means its done.
			extractedDir := filepath.Join(tt.startDir, tt.extractedDirName)

			// Setup cleanup to run even if test fails
			t.Cleanup(func() {
				cleanupWithRetry(t, extractedDir, "extracted directory")
				cleanupWithRetry(t, zipFile, "zip file")
			})
			assert.Eventually(t, func() bool {
				for _, f := range tt.expectedFilesAfterExtract {
					_, err := os.Stat(filepath.Join(extractedDir, f))
					if err != nil {
						return false
					}
				}
				return true
			}, DefaultTestTimeout, DefaultTestTick, "Extraction of files failed Required - [%s]+%v",
				extractedDir, tt.expectedFilesAfterExtract)
		})
	}

	t.Run("Compress on Empty panel", func(t *testing.T) {
		NewTestTeaProgWithEventLoop(t, defaultTestModel(dir2)).
			SendKey(common.Hotkeys.CompressFile[0])
		// Should not crash. Nothing should happen. If there is a crash, it will be caught
		entries, err := os.ReadDir(dir2)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})
}

func TestPasteItem(t *testing.T) {
	curTestDir := t.TempDir()
	sourceDir := filepath.Join(curTestDir, "source")
	destDir := filepath.Join(curTestDir, "dest")
	subDir := filepath.Join(sourceDir, "subdir")
	file1 := filepath.Join(sourceDir, "file1.txt")
	file2 := filepath.Join(sourceDir, "file2.txt")
	dirFile1 := filepath.Join(subDir, "dirfile1.txt")

	utils.SetupDirectories(t, curTestDir, sourceDir, destDir, subDir)
	utils.SetupFiles(t, file1, file2, dirFile1)

	testdata := []struct {
		name                 string
		startDir             string
		targetDir            string
		itemName             string
		isCut                bool
		selectMode           bool
		selectedItems        []string
		shouldClipboardClear bool
		shouldOriginalExist  bool
		expectedDestFiles    []string
		shouldPreventPaste   bool
		description          string
	}{
		{
			name:                 "Copy Single File",
			startDir:             sourceDir,
			targetDir:            destDir,
			itemName:             "file1.txt",
			isCut:                false,
			selectMode:           false,
			selectedItems:        nil,
			shouldClipboardClear: false,
			shouldOriginalExist:  true,
			expectedDestFiles:    []string{"file1.txt"},
			shouldPreventPaste:   false,
			description:          "Copy a single file from source to destination",
		},
		{
			name:                 "Cut Single File",
			startDir:             sourceDir,
			targetDir:            destDir,
			itemName:             "file2.txt",
			isCut:                true,
			selectMode:           false,
			selectedItems:        nil,
			shouldClipboardClear: true,
			shouldOriginalExist:  false,
			expectedDestFiles:    []string{"file2.txt"},
			shouldPreventPaste:   false,
			description:          "Cut a single file from source to destination",
		},
		{
			name:                 "Cut Directory into Same Location",
			startDir:             sourceDir,
			targetDir:            sourceDir, // Same directory
			itemName:             "subdir",
			isCut:                true,
			selectMode:           false,
			selectedItems:        nil,
			shouldClipboardClear: false,      // Should not clear because paste should be prevented
			shouldOriginalExist:  true,       // Should still exist because paste prevented
			expectedDestFiles:    []string{}, // No files should be created in dest
			shouldPreventPaste:   true,
			description:          "Cutting directory into same location should be prevented",
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := setupModelAndPerformOperation(t, tt.startDir, tt.selectMode, tt.itemName, tt.selectedItems, tt.isCut)
			p := NewTestTeaProgWithEventLoop(t, m)
			// Navigate to target directory
			navigateToTargetDir(t, m, tt.startDir, tt.targetDir)

			// Get original file path for existence check
			originalPath := getOriginalPath(tt.selectMode, tt.itemName, tt.startDir)

			// Perform paste operation
			p.SendKey(common.Hotkeys.PasteItems[0])

			// Verify results based on whether paste should be prevented
			if tt.shouldPreventPaste {
				verifyPreventedPasteResults(t, m, originalPath)
			} else {
				verifySuccessfulPasteResults(
					t,
					tt.targetDir,
					tt.expectedDestFiles,
					originalPath,
					tt.shouldOriginalExist,
				)
			}
			// Checking separately, as this is something independent of tt.shouldPreventPaste
			if tt.shouldClipboardClear {
				// Wait for the Paste Model message to reach to Model via bubble tea event loop, that will clear clipboard
				// TODO: There are two eventually here in this test. A bit inefficient.
				// We have different async activities, create of files, completion of process message reaching processbar, model msg reaching model. Ideally we would like to have one final check, that is process completion message reaching model, and then check all conditions serially one be one.
				// For that there, might be need to implement ioReqDone count in model message, or a count per process type, or even an full fledged async manager.
				assert.Eventually(t, func() bool {
					return len(p.m.clipboard.GetItems()) == 0
				}, DefaultTestTimeout, DefaultTestTick, "Clipboard should be cleared after successful cut-paste")
			} else {
				assert.NotEmpty(t, p.m.clipboard.GetItems(), "Clipboard should remain after copy-paste")
			}
		})
	}

	// Special test cases that don't fit the table-driven pattern
	t.Run("Paste with Empty Clipboard", func(t *testing.T) {
		emptyTestDir := filepath.Join(curTestDir, "empty_test")
		utils.SetupDirectories(t, emptyTestDir)
		m := defaultTestModel(emptyTestDir)
		p := NewTestTeaProgWithEventLoop(t, m)

		// Ensure clipboard is empty
		m.clipboard.Reset(false)

		// Get initial count
		entriesBefore, err := os.ReadDir(emptyTestDir)
		require.NoError(t, err)

		// Attempt to paste (should do nothing)
		p.SendKey(common.Hotkeys.PasteItems[0])

		// Should not crash and no new files should be created
		entriesAfter, err := os.ReadDir(emptyTestDir)
		require.NoError(t, err)

		assert.Len(t, entriesAfter, len(entriesBefore),
			"No new files should be created when pasting with empty clipboard")
	})

	t.Run("Multiple Items Copy and Paste", func(t *testing.T) {
		// Create fresh files for this test
		multiFile1 := filepath.Join(sourceDir, "multi1.txt")
		multiFile2 := filepath.Join(sourceDir, "multi2.txt")
		utils.SetupFiles(t, multiFile1, multiFile2)

		selectedItems := []string{multiFile1, multiFile2}
		m := setupModelAndPerformOperation(t, sourceDir, true, "", selectedItems, false)
		p := NewTestTeaProgWithEventLoop(t, m)

		// Navigate to destination
		navigateToTargetDir(t, m, sourceDir, destDir)

		// Paste items
		p.SendKey(common.Hotkeys.PasteItems[0])

		// Verify both files were copied
		expectedDestFiles := []string{"multi1.txt", "multi2.txt"}
		verifyDestinationFiles(t, destDir, expectedDestFiles)
	})

	t.Run("Cut into Subdirectory Prevention", func(t *testing.T) {
		// Create a separate subdirectory for this test to avoid conflicts with table-driven tests
		testSubDir := filepath.Join(sourceDir, "testsubdir")
		testDirFile := filepath.Join(testSubDir, "testdirfile.txt")
		utils.SetupDirectories(t, testSubDir)
		utils.SetupFiles(t, testDirFile)

		// Test the logic that prevents cutting a directory into its subdirectory
		m := setupModelAndPerformOperation(t, sourceDir, false, "testsubdir", nil, true)
		p := NewTestTeaProgWithEventLoop(t, m)

		// Navigate into the subdirectory and try to paste there (should be prevented)
		navigateToTargetDir(t, m, sourceDir, testSubDir)
		p.SendKey(common.Hotkeys.PasteItems[0])

		// Directory should still exist in original location after prevention
		assert.DirExists(t, testSubDir, "Directory should still exist after failed paste into subdirectory")
	})

	t.Run("Duplicate File Handling", func(t *testing.T) {
		// Create a file to copy
		dupFile := filepath.Join(sourceDir, "duplicate.txt")
		utils.SetupFiles(t, dupFile)

		m := setupModelAndPerformOperation(t, sourceDir, false, "duplicate.txt", nil, false)
		p := NewTestTeaProgWithEventLoop(t, m)
		// Navigate to destination and paste
		navigateToTargetDir(t, m, sourceDir, destDir)
		p.SendKey(common.Hotkeys.PasteItems[0])

		// Verify first copy
		verifyDestinationFiles(t, destDir, []string{"duplicate.txt"})

		// Paste again to test duplicate handling
		p.SendKey(common.Hotkeys.PasteItems[0])

		// Verify duplicate file with different name
		verifyDestinationFiles(t, destDir, []string{"duplicate(1).txt"})
	})
}

// ------  Very specific utilities that are required for this test case file only

// Helper function to setup model and perform copy/cut operation
func setupModelAndPerformOperation(t *testing.T, startDir string, useSelectMode bool,
	itemName string, selectedItems []string, isCut bool) *model {
	t.Helper()
	m := defaultTestModel(startDir)
	TeaUpdate(m, nil)

	setupPanelModeAndSelection(t, m, useSelectMode, itemName, selectedItems)
	performCopyOrCutOperation(t, m, isCut)

	selectedItemsCount := len(selectedItems)
	if !useSelectMode {
		selectedItemsCount = 1
	}
	verifyClipboardState(t, m, isCut, useSelectMode, selectedItemsCount)

	return m
}

func ensureOneProcessDone(t *testing.T, m *model) {
	// Don't attempt to print
	// m.processBarModel.GetProcessesSlice() in the failure message
	// This will print values calculated at the beginning of the call
	require.Eventually(t, func() bool {
		processes := m.processBarModel.GetProcessesSlice()
		return len(processes) == 1 && processes[0].State == processbar.Successful
	}, DefaultTestTimeout, DefaultTestTick, "Compress process not done")
}

// Duct tape to have less flaky tests in windows
func cleanupWithRetry(t *testing.T, path, label string) {
	var lastErr error
	ok := assert.Eventually(t, func() bool {
		lastErr = os.RemoveAll(path)
		return lastErr == nil
	}, DefaultTestTimeout, DefaultTestTick)
	if !ok {
		t.Fatalf("Failed to remove %s %q: %v", label, path, lastErr)
	}
}

func TestRunFileProcessorMutex(t *testing.T) {
	t.Run("The mutex mutexErrorModal must be locked before run processor ", func(t *testing.T) {
		m := prepareLockUnlockTest(t)
		finalizer := func(state processbar.ProcessState, reqID int) tea.Msg { return NewDeleteOperationMsg(state, reqID) }
		processor := func(items []string) (processbar.Process, []string) {
			assert.False(t, m.mutexErrorModal.TryLock())
			return processbar.NewProcess("1", "test", processbar.OpCopy, 10), []string{}
		}
		_ = m.runFileProcessor(processor, finalizer, []string{"file1", "file2"}, 1)
	})

	t.Run("The mutex mutexErrorModal must be unlocked after successful processing. We can see new Error modal window",
		func(t *testing.T) {
			m := prepareLockUnlockTest(t)
			finalizer := func(state processbar.ProcessState, reqID int) tea.Msg { return NewDeleteOperationMsg(state, reqID) }
			processor := func(items []string) (processbar.Process, []string) {
				assert.False(t, m.mutexErrorModal.TryLock())
				process := processbar.NewProcess("1", "test", processbar.OpCopy, 10)
				process.State = processbar.Successful
				return process, []string{}
			}
			result := m.runFileProcessor(processor, finalizer, []string{"file1", "file2"}, 1)
			_, ok := result.(DeleteOperationMsg)
			assert.True(t, ok)
			assert.True(t, m.mutexErrorModal.TryLock())
		})

	t.Run("Failed processing. we have todo files. mutexErrorModal must be locked. Waits user choice",
		func(t *testing.T) {
			m := prepareLockUnlockTest(t)
			finalizer := func(state processbar.ProcessState, reqID int) tea.Msg { return NewDeleteOperationMsg(state, reqID) }
			processor := func(items []string) (processbar.Process, []string) {
				assert.False(t, m.mutexErrorModal.TryLock())
				process := processbar.NewProcess("1", "test", processbar.OpCopy, 10)
				process.State = processbar.Failed
				return process, []string{"test1"}
			}
			result := m.runFileProcessor(processor, finalizer, []string{"file1", "file2"}, 1)
			_, ok := result.(SpfErrorModalUpdateMsg)
			assert.True(t, ok)
			assert.False(t, m.mutexErrorModal.TryLock())
		})

	t.Run("The mutex mutexErrorModal must be unlocked after failed processing, when we haven't todo files",
		func(t *testing.T) {
			m := prepareLockUnlockTest(t)
			finalizer := func(state processbar.ProcessState, reqID int) tea.Msg { return NewDeleteOperationMsg(state, reqID) }
			processor := func(items []string) (processbar.Process, []string) {
				assert.False(t, m.mutexErrorModal.TryLock())
				process := processbar.NewProcess("1", "test", processbar.OpCopy, 10)
				process.State = processbar.Failed
				return process, []string{}
			}
			result := m.runFileProcessor(processor, finalizer, []string{"file1", "file2"}, 1)
			_, ok := result.(DeleteOperationMsg)
			assert.True(t, ok)
			assert.True(t, m.mutexErrorModal.TryLock())
		})
}
