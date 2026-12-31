package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/pkg/utils"

	"github.com/yorukot/superfile/src/internal/ui/filepanel"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/processbar"
	"github.com/yorukot/superfile/src/internal/undo"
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

func TestFormatFileErrorNamesOperation(t *testing.T) {
	dir := t.TempDir()
	err := utils.MoveNoReplace(filepath.Join(dir, "missing"), filepath.Join(dir, "new"))
	require.Error(t, err)
	assert.Contains(t, formatFileError(processbar.OpCut, "missing", err), "Moving missing")
	assert.Contains(t, formatFileError(processbar.OpDelete, "missing", err), "Deleting missing")

	linkErr := &os.LinkError{Op: "symlink", Old: "target", New: "tmp/link", Err: os.ErrPermission}
	assert.Equal(t, "Moving src: \n"+os.ErrPermission.Error(), formatFileError(processbar.OpCut, "src", linkErr))
	assert.Equal(t, "Moving src: \nremove tmp yourself: "+os.ErrPermission.Error(),
		formatFileError(processbar.OpCut, "src", fmt.Errorf("remove tmp yourself: %w", linkErr)))
}

func TestMoveElementKeepsExisting(t *testing.T) {
	t.Run("File", func(t *testing.T) {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "a", "test.txt"), filepath.Join(dir, "b", "test.txt")
		utils.SetupDirectories(t, filepath.Dir(src), filepath.Dir(dst))
		utils.SetupFilesWithData(t, []byte("A"), src)
		utils.SetupFilesWithData(t, []byte("B"), dst)

		moved, err := moveElement(src, dst)
		require.NoError(t, err)
		assert.NoFileExists(t, src)
		requireContent(t, dst, "B")
		assert.Equal(t, filepath.Join(dir, "b", "test(1).txt"), moved)
		requireContent(t, moved, "A")
	})

	t.Run("Directory is not merged", func(t *testing.T) {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "a", "data"), filepath.Join(dir, "b", "data")
		utils.SetupDirectories(t, src, dst)
		utils.SetupFilesWithData(t, []byte("A"), filepath.Join(src, "test.txt"))
		utils.SetupFilesWithData(t, []byte("B"), filepath.Join(dst, "test.txt"))

		moved, err := moveElement(src, dst)
		require.NoError(t, err)
		assert.NoDirExists(t, src)
		requireContent(t, filepath.Join(dst, "test.txt"), "B")
		assert.Equal(t, filepath.Join(dir, "b", "data(1)"), moved)
		requireContent(t, filepath.Join(moved, "test.txt"), "A")
	})

	t.Run("Dangling symlink", func(t *testing.T) {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "a", "test.txt"), filepath.Join(dir, "b", "test.txt")
		utils.SetupDirectories(t, filepath.Dir(src), filepath.Dir(dst))
		utils.SetupFilesWithData(t, []byte("A"), src)
		if err := os.Symlink("missing", dst); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}

		moved, err := moveElement(src, dst)
		require.NoError(t, err)
		target, err := os.Readlink(dst)
		require.NoError(t, err)
		assert.Equal(t, "missing", target)
		assert.Equal(t, filepath.Join(dir, "b", "test(1).txt"), moved)
		requireContent(t, moved, "A")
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

func requireContent(t *testing.T, path, content string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, content, string(data))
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
		finalizer := func(state processbar.ProcessState, reqID int) tea.Msg {
			return NewDeleteOperationMsg(state, undo.Entry{}, reqID)
		}
		processor := func(items []string) (processbar.Process, []string) {
			assert.False(t, m.mutexErrorModal.TryLock())
			return processbar.NewProcess("1", "test", processbar.OpCopy, 10), []string{}
		}
		_ = m.runFileProcessor(processor, finalizer, []string{"file1", "file2"}, 1)
	})

	t.Run("The mutex mutexErrorModal must be unlocked after successful processing. We can see new Error modal window",
		func(t *testing.T) {
			m := prepareLockUnlockTest(t)
			finalizer := func(state processbar.ProcessState, reqID int) tea.Msg {
				return NewDeleteOperationMsg(state, undo.Entry{}, reqID)
			}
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
			finalizer := func(state processbar.ProcessState, reqID int) tea.Msg {
				return NewDeleteOperationMsg(state, undo.Entry{}, reqID)
			}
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
			finalizer := func(state processbar.ProcessState, reqID int) tea.Msg {
				return NewDeleteOperationMsg(state, undo.Entry{}, reqID)
			}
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
