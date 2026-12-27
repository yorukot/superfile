package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	variable "github.com/yorukot/superfile/src/config"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
	"github.com/yorukot/superfile/src/internal/ui/notify"
	"github.com/yorukot/superfile/src/pkg/utils"
)

const (
	vimTestFiles   = 200
	defaultHotkeys = "hotkeys.toml"
	vimHotkeys     = "vimHotkeys.toml"
)

// vimTestModel opens a directory with the files f000 to f199
func vimTestModel(t *testing.T, hotkeysFile string, vimMotions bool) *model {
	t.Helper()
	loadHotkeys := func(file string) {
		require.NoError(t, common.PopulateHotkeyFromFile(filepath.Join("..", "superfile_config", file)))
	}
	t.Cleanup(func() {
		common.Config.VimMotions = false
		loadHotkeys(defaultHotkeys)
	})
	common.Config.VimMotions = vimMotions
	loadHotkeys(hotkeysFile)

	dir := t.TempDir()
	files := make([]string, vimTestFiles)
	for i := range files {
		files[i] = filepath.Join(dir, fmt.Sprintf("f%03d", i))
	}
	utils.SetupFiles(t, files...)
	m := defaultTestModel(dir)
	// Deletes are permanent, to not fill the trash of the machine
	m.hasTrash = false
	require.Equal(t, vimTestFiles, m.getFocusedFilePanel().ElemCount())
	return m
}

func typeKeys(m *model, keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, key := range keys {
		cmd = TeaUpdate(m, utils.TeaRuneKeyMsg(key))
	}
	return cmd
}

// applyMsgs runs cmd and gives the messages of the wanted type to the model
func applyMsgs[T tea.Msg](t *testing.T, m *model, cmd tea.Cmd) {
	t.Helper()
	found := false
	var run func(cmd tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		switch msg := ExecuteTeaCmdWithTimeout(cmd, DefaultTestTimeout).(type) {
		case tea.BatchMsg:
			for _, curCmd := range msg {
				run(curCmd)
			}
		case T:
			found = true
			TeaUpdate(m, msg)
		}
	}
	run(cmd)
	require.True(t, found, "expected message was not sent")
}

func fileNames(paths []string) []string {
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = filepath.Base(path)
	}
	return names
}

func fileRange(first, last int) []string {
	names := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		names = append(names, fmt.Sprintf("f%03d", i))
	}
	return names
}

func selectedNames(m *model) []string {
	return fileNames(m.getFocusedFilePanel().GetSelectedLocationsSortedAsVisible())
}

func assertNothingSelected(t *testing.T, m *model) {
	t.Helper()
	assert.Equal(t, filepanel.BrowserMode, m.getFocusedFilePanel().PanelMode)
	assert.Zero(t, m.getFocusedFilePanel().SelectedCount())
}

func TestVimMotions(t *testing.T) {
	last := vimTestFiles - 1
	page := vimTestModel(t, vimHotkeys, true).getFocusedFilePanel().PanelElementHeight()
	require.Greater(t, page, 4)
	require.Less(t, page, 50)

	testdata := []struct {
		name     string
		start    int
		keys     []string
		expected int
	}{
		{"j", 5, []string{"j"}, 6},
		{"k", 5, []string{"k"}, 4},
		{"single k wraps around", 0, []string{"k"}, last},
		{"single j wraps around", last, []string{"j"}, 0},
		{"count", 0, []string{"1", "0", "j"}, 10},
		{"count up", 20, []string{"3", "k"}, 17},
		{"count clamps at the top", 1, []string{"5", "k"}, 0},
		{"count clamps at the end", last, []string{"1", "j"}, last},
		{"huge count", 1, []string{"9", "9", "9", "9", "9", "9", "9", "j"}, last},
		{"0 is no count", 5, []string{"0", "j"}, 6},
		{"gg", 20, []string{"g", "g"}, 0},
		{"5gg", 20, []string{"5", "g", "g"}, 4},
		{"G", 0, []string{"G"}, last},
		{"5G", 0, []string{"5", "G"}, 4},
		{"999G", 0, []string{"9", "9", "9", "G"}, last},
		{"half page down", 0, []string{"ctrl+d"}, page / 2},
		{"half page up", 100, []string{"ctrl+u"}, 100 - page/2},
		{"page down", 0, []string{"ctrl+f"}, page},
		{"two pages down", 0, []string{"2", "ctrl+f"}, 2 * page},
		{"page up", 100, []string{"ctrl+b"}, 100 - page},
		{"page_down key", 0, []string{"pgdown"}, page},
		{"page_up key", 1, []string{"pgup"}, 0},
		// The cursor starts at the bottom of the screen
		{"H", 100, []string{"H"}, 100 - page + 1},
		{"3H", 100, []string{"3", "H"}, 100 - page + 3},
		{"L", 0, []string{"L"}, page - 1},
		{"3L", 0, []string{"3", "L"}, page - 3},
		{"M", 0, []string{"M"}, (page - 1) / 2},
		{"unknown key after g does nothing", 5, []string{"g", "j"}, 5},
		{"esc drops the count", 0, []string{"5", "esc", "j"}, 1},
		{"esc drops the g", 5, []string{"g", "esc", "g", "j"}, 5},
	}
	for _, hotkeysFile := range []string{defaultHotkeys, vimHotkeys} {
		for _, tt := range testdata {
			t.Run(hotkeysFile+" "+tt.name, func(t *testing.T) {
				m := vimTestModel(t, hotkeysFile, true)
				m.getFocusedFilePanel().SetCursorPosition(tt.start)
				typeKeys(m, tt.keys...)
				assert.Equal(t, tt.expected, m.getFocusedFilePanel().GetCursor())
				assert.Equal(t, nonePanelFocus, m.focusPanel)
				assert.False(t, m.notifyModel.IsOpen())
				assertNothingSelected(t, m)
			})
		}
	}
}

// Every case ends with a copy or cut, so the clipboard shows the range
func TestVimRanges(t *testing.T) {
	testdata := []struct {
		name        string
		start       int
		keys        []string
		first, last int
	}{
		{"yy", 3, []string{"y", "y"}, 3, 3},
		{"3yy", 3, []string{"3", "y", "y"}, 3, 5},
		{"y3y", 3, []string{"y", "3", "y"}, 3, 5},
		{"yj", 3, []string{"y", "j"}, 3, 4},
		{"y3j", 3, []string{"y", "3", "j"}, 3, 6},
		{"2y3j", 3, []string{"2", "y", "3", "j"}, 3, 9},
		{"y2k", 3, []string{"y", "2", "k"}, 1, 3},
		{"yG", 195, []string{"y", "G"}, 195, 199},
		{"yG on the last item", 199, []string{"y", "G"}, 199, 199},
		{"y7G", 3, []string{"y", "7", "G"}, 3, 6},
		{"ygg", 3, []string{"y", "g", "g"}, 0, 3},
		{"5yy clamps", 198, []string{"5", "y", "y"}, 198, 199},
		{"x", 3, []string{"x"}, 3, 3},
		{"xx is x twice", 3, []string{"x", "x"}, 3, 3},
		{"3x", 3, []string{"3", "x"}, 3, 5},
		{"3x clamps", 198, []string{"3", "x"}, 198, 199},
		{"3x on the last item", 199, []string{"3", "x"}, 199, 199},

		{"v", 3, []string{"v", "y"}, 3, 3},
		{"V", 3, []string{"V", "j", "j", "y"}, 3, 5},
		{"visual count", 3, []string{"v", "3", "j", "y"}, 3, 6},
		{"visual shrinks", 3, []string{"v", "3", "j", "k", "y"}, 3, 5},
		{"visual over the start", 3, []string{"v", "j", "k", "k", "y"}, 2, 3},
		{"visual G", 195, []string{"v", "G", "y"}, 195, 199},
		{"visual gg", 3, []string{"v", "g", "g", "y"}, 0, 3},
		{"visual does not wrap", 1, []string{"v", "k", "k", "k", "y"}, 0, 1},
		{"visual J", 3, []string{"v", "J", "J", "y"}, 3, 5},
		{"visual cut", 3, []string{"v", "j", "x"}, 3, 4},
	}
	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := vimTestModel(t, vimHotkeys, true)
			panel := m.getFocusedFilePanel()
			panel.SetCursorPosition(tt.start)
			typeKeys(m, tt.keys...)
			assert.Equal(t, fileRange(tt.first, tt.last), fileNames(m.clipboard.GetItems()))
			assert.Equal(t, tt.keys[len(tt.keys)-1] == "x", m.clipboard.IsCut())
			assert.Equal(t, tt.first, panel.GetCursor())
			assertNothingSelected(t, m)
		})
	}
}

func TestVimFailedOperators(t *testing.T) {
	last := vimTestFiles - 1
	testdata := []struct {
		name  string
		start int
		keys  []string
	}{
		{"yj on the last item", last, []string{"y", "j"}},
		{"dj on the last item", last, []string{"d", "j"}},
		{"2dd on the last item", last, []string{"2", "d", "d"}},
		{"dk on the first item", 0, []string{"d", "k"}},
		{"no motion", 5, []string{"d", "z"}},
		{"other operator", 5, []string{"d", "y"}},
		{"unknown g command", 5, []string{"d", "g", "j"}},
		{"cut key", 5, []string{"d", "x"}},
		{"esc", 5, []string{"d", "esc"}},
	}
	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := vimTestModel(t, vimHotkeys, true)
			m.getFocusedFilePanel().SetCursorPosition(tt.start)
			typeKeys(m, tt.keys...)
			assert.Equal(t, tt.start, m.getFocusedFilePanel().GetCursor())
			assert.Empty(t, m.clipboard.GetItems())
			assert.False(t, m.notifyModel.IsOpen())
			assert.False(t, m.zoxideModal.IsOpen())
			assertNothingSelected(t, m)

			typeKeys(m, "g", "g")
			assert.Zero(t, m.getFocusedFilePanel().GetCursor(), "nothing of the command may be left")
		})
	}
}

func TestVimEmptyDirectory(t *testing.T) {
	m := vimTestModel(t, vimHotkeys, true)
	require.NoError(t, m.updateCurrentFilePanelDir(t.TempDir()))
	TeaUpdate(m, nil)
	require.True(t, m.getFocusedFilePanel().Empty())
	typeKeys(m, "j", "5", "j", "G", "g", "g", "H", "M", "L", "ctrl+d", "d", "d", "y", "G", "v", "j", "d", "x", "3", "x")
	assert.False(t, m.notifyModel.IsOpen())
}

func TestVimDelete(t *testing.T) {
	testdata := []struct {
		name        string
		start       int
		keys        []string
		first, last int
		// After esc in the confirm dialog
		cancelCursor  int
		keepSelection bool
	}{
		{"dd", 3, []string{"d", "d"}, 3, 3, 3, false},
		{"3dd", 3, []string{"3", "d", "d"}, 3, 5, 3, false},
		{"D", 3, []string{"D"}, 3, 3, 3, false},
		{"3D", 3, []string{"3", "D"}, 3, 5, 3, false},
		{"9D clamps", 197, []string{"9", "D"}, 197, 199, 197, false},
		{"d2k", 5, []string{"d", "2", "k"}, 3, 5, 5, false},
		{"dgg", 5, []string{"d", "g", "g"}, 0, 5, 5, false},
		{"dG", 190, []string{"d", "G"}, 190, 199, 190, false},
		{"visual d", 3, []string{"v", "j", "j", "d"}, 3, 5, 5, true},
		{"visual D", 3, []string{"v", "j", "D"}, 3, 4, 4, true},
	}
	for _, tt := range testdata {
		t.Run(tt.name+" cancelled", func(t *testing.T) {
			m := vimTestModel(t, vimHotkeys, true)
			panel := m.getFocusedFilePanel()
			panel.SetCursorPosition(tt.start)
			typeKeys(m, tt.keys...)
			require.True(t, m.notifyModel.IsOpen(), "the dialog must open without delay")
			require.Equal(t, notify.PermanentDeleteAction, m.notifyModel.GetConfirmAction())
			assert.Equal(t, fileRange(tt.first, tt.last), selectedNames(m))

			// Keys typed ahead go to the dialog
			typeKeys(m, "j", "esc")
			assert.False(t, m.notifyModel.IsOpen())
			assert.Equal(t, tt.cancelCursor, panel.GetCursor())
			if tt.keepSelection {
				assert.Equal(t, fileRange(tt.first, tt.last), selectedNames(m))
			} else {
				assertNothingSelected(t, m)
			}
		})
		t.Run(tt.name+" confirmed", func(t *testing.T) {
			m := vimTestModel(t, vimHotkeys, true)
			panel := m.getFocusedFilePanel()
			panel.SetCursorPosition(tt.start)
			typeKeys(m, tt.keys...)
			cmd := typeKeys(m, "enter")
			assertNothingSelected(t, m)
			assert.Equal(t, tt.first, panel.GetCursor())

			applyMsgs[DeleteOperationMsg](t, m, cmd)
			for i, name := range fileRange(0, vimTestFiles-1) {
				_, err := os.Lstat(filepath.Join(panel.Location, name))
				assert.Equal(t, i >= tt.first && i <= tt.last, os.IsNotExist(err), name)
			}
			assertNothingSelected(t, m)
		})
	}
}

func TestVimLargeDirectoryIsNotStale(t *testing.T) {
	m := vimTestModel(t, vimHotkeys, true)
	panel := m.getFocusedFilePanel()
	require.GreaterOrEqual(t, panel.ElemCount(), filepanel.ReRenderChunkDivisor)
	// Large directories are read again after a delay. This makes sure that it does not pass here
	startDelay := func() { panel.LastTimeGetElement = time.Now().Add(time.Hour) }

	startDelay()
	applyMsgs[DeleteOperationMsg](t, m, typeKeys(m, "d", "d", "enter"))
	assert.Equal(t, "f001", panel.GetFocusedItem().Name)

	startDelay()
	typeKeys(m, "/", "f", "1", "5")
	require.Equal(t, vimTestFiles-1, panel.ElemCount(), "test needs a list that is not filtered yet")
	typeKeys(m, "enter", "n")
	assert.Less(t, panel.ElemCount(), vimTestFiles/2)
	assert.Equal(t, 1, panel.GetCursor())

	typeKeys(m, "/", "esc")
	assert.Equal(t, vimTestFiles-1, panel.ElemCount())
}

func TestVimCursorAfterDeletingLastItems(t *testing.T) {
	assertOnLast := func(t *testing.T, m *model, name string) {
		t.Helper()
		panel := m.getFocusedFilePanel()
		assert.Equal(t, name, panel.GetFocusedItem().Name)
		assert.Equal(t, panel.ElemCount()-1, panel.GetCursor())
		assert.Equal(t, panel.ElemCount()-panel.PanelElementHeight(), panel.GetRenderIndex(), "screen must be filled")
	}
	t.Run("Repeated dd", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, true)
		typeKeys(m, "G")
		for _, name := range []string{"f198", "f197"} {
			applyMsgs[DeleteOperationMsg](t, m, typeKeys(m, "d", "d", "enter"))
			assertOnLast(t, m, name)
		}
		applyMsgs[DeleteOperationMsg](t, m, typeKeys(m, "V", "5", "k", "d", "enter"))
		assertOnLast(t, m, "f191")
	})
	t.Run("Late refresh", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, true)
		panel := m.getFocusedFilePanel()
		typeKeys(m, "1", "9", "9", "G")
		// Both deletes finish before the list is read again
		panel.LastTimeGetElement = time.Now().Add(time.Hour)
		first := typeKeys(m, "d", "d", "enter")
		second := typeKeys(m, "j", "d", "d", "enter")
		for _, name := range fileRange(198, 199) {
			require.NoError(t, os.Remove(filepath.Join(panel.Location, name)))
		}
		require.Equal(t, vimTestFiles, panel.ElemCount())
		applyMsgs[DeleteOperationMsg](t, m, first)
		assertOnLast(t, m, "f197")
		applyMsgs[DeleteOperationMsg](t, m, second)
		assertOnLast(t, m, "f197")
	})
	t.Run("Search still starts at the first match", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, true)
		panel := m.getFocusedFilePanel()
		typeKeys(m, "G", "/")
		panel.LastTimeGetElement = time.Now().Add(time.Hour)
		typeKeys(m, "f", "1", "5")
		require.Equal(t, vimTestFiles, panel.ElemCount())
		typeKeys(m, "enter")
		require.Less(t, panel.ElemCount(), vimTestFiles)
		assert.Zero(t, panel.GetCursor())
	})
	t.Run("Option off", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, false)
		typeKeys(m, "k")
		applyMsgs[NotifyModalUpdateMsg](t, m, typeKeys(m, "d"))
		applyMsgs[DeleteOperationMsg](t, m, typeKeys(m, "enter"))
		m.fileModel.UpdateFilePanelsIfNeeded(true)
		assert.Zero(t, m.getFocusedFilePanel().GetCursor())
	})
}

// Files can disappear while the delete dialog is open
func TestVimRangeItemsGone(t *testing.T) {
	openDialog := func(t *testing.T, start int, keys []string, gone []string) *model {
		t.Helper()
		m := vimTestModel(t, vimHotkeys, true)
		panel := m.getFocusedFilePanel()
		panel.SetCursorPosition(start)
		typeKeys(m, keys...)
		require.True(t, m.notifyModel.IsOpen())
		for _, name := range gone {
			require.NoError(t, os.Remove(filepath.Join(panel.Location, name)))
		}
		m.fileModel.UpdateFilePanelsIfNeeded(true)
		return m
	}
	testdata := []struct {
		name  string
		start int
		keys  []string
		gone  []string
		// Focused item after the dialog
		cancelled, confirmed string
	}{
		{"first item of 3dd", 5, []string{"3", "d", "d"}, fileRange(5, 5), "f006", "f008"},
		{"start of d2k", 5, []string{"d", "2", "k"}, fileRange(5, 5), "f003", "f006"},
		{"item before d2k", 5, []string{"d", "2", "k"}, fileRange(0, 0), "f005", "f006"},
		{"whole range", 5, []string{"3", "d", "d"}, fileRange(5, 7), "f008", "f008"},
		{"whole range at the end", 198, []string{"d", "G"}, fileRange(198, 199), "f197", "f197"},
	}
	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := openDialog(t, tt.start, tt.keys, tt.gone)
			typeKeys(m, "esc")
			assert.Equal(t, tt.cancelled, m.getFocusedFilePanel().GetFocusedItem().Name)
			assertNothingSelected(t, m)

			m = openDialog(t, tt.start, tt.keys, tt.gone)
			applyMsgs[DeleteOperationMsg](t, m, typeKeys(m, "enter"))
			assert.Equal(t, tt.confirmed, m.getFocusedFilePanel().GetFocusedItem().Name)
			assertNothingSelected(t, m)
		})
	}
	t.Run("start of a visual range", func(t *testing.T) {
		m := openDialog(t, 5, []string{"v", "2", "j", "d"}, fileRange(5, 5))
		typeKeys(m, "esc")
		assert.Equal(t, fileRange(6, 7), selectedNames(m))
		// The range starts over where the cursor is
		typeKeys(m, "j")
		assert.Equal(t, fileRange(9, 9), selectedNames(m))
	})
	t.Run("empty list", func(t *testing.T) {
		for _, closeKey := range []string{"esc", "enter"} {
			m := openDialog(t, 5, []string{"3", "d", "d"}, fileRange(0, vimTestFiles-1))
			require.True(t, m.getFocusedFilePanel().Empty())
			typeKeys(m, closeKey)
			assertNothingSelected(t, m)
		}
	})
}

func TestVimSelectionSurvivesEarlierDelete(t *testing.T) {
	m := vimTestModel(t, vimHotkeys, true)
	deleteCmd := typeKeys(m, "d", "d", "enter")
	// The next command is typed before the first delete is done
	typeKeys(m, "5", "j", "v", "j")
	applyMsgs[DeleteOperationMsg](t, m, deleteCmd)
	assert.Equal(t, fileRange(5, 6), selectedNames(m))
}

func TestVimManualSelection(t *testing.T) {
	m := vimTestModel(t, vimHotkeys, true)
	panel := m.getFocusedFilePanel()
	require.Contains(t, common.Hotkeys.ChangePanelMode, "m")

	typeKeys(m, "m")
	assert.Equal(t, filepanel.SelectMode, panel.PanelMode)
	assert.Zero(t, panel.SelectedCount(), "change_panel_mode selects nothing by itself")
	typeKeys(m, "enter", "2", "j", "enter")
	assert.Equal(t, []string{"f000", "f002"}, selectedNames(m))
	applyMsgs[NotifyModalUpdateMsg](t, m, typeKeys(m, "d"))
	typeKeys(m, "esc")
	assert.Equal(t, []string{"f000", "f002"}, selectedNames(m))

	applyMsgs[NotifyModalUpdateMsg](t, m, typeKeys(m, "d"))
	applyMsgs[DeleteOperationMsg](t, m, typeKeys(m, "enter"))
	assert.Equal(t, filepanel.SelectMode, panel.PanelMode)
	assert.Zero(t, panel.SelectedCount())
	assert.Equal(t, vimTestFiles-2, panel.ElemCount())
	typeKeys(m, "m")
	assertNothingSelected(t, m)

	// Single picks after a range
	typeKeys(m, "g", "g", "v", "2", "j", "enter", "j", "j", "enter")
	assert.Equal(t, []string{"f001", "f003", "f006"}, selectedNames(m))
	typeKeys(m, "m")
	assertNothingSelected(t, m)
}

func TestVimRangeStopsWhenListIsReordered(t *testing.T) {
	testdata := []struct {
		name string
		keys []string
	}{
		{"reverse sort", []string{"R"}},
		{"sort menu", []string{"o", "j", "j", "enter"}},
		{"dotfiles", []string{"."}},
		// They also act on the file panel while the sidebar has the focus
		{"reverse sort from the sidebar", []string{"ctrl+s", "R", "ctrl+s"}},
		{"sort menu from the sidebar", []string{"ctrl+s", "o", "j", "j", "enter", "ctrl+s"}},
		{"dotfiles from the sidebar", []string{"ctrl+s", ".", "ctrl+s"}},
		{"dotfiles from another panel", []string{"N", ".", "shift+tab"}},
	}
	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := vimTestModel(t, vimHotkeys, true)
			location := m.getFocusedFilePanel().Location
			// Keep the user's file
			dotFiles := variable.ToggleDotFile
			variable.ToggleDotFile = filepath.Join(t.TempDir(), "toggleDotFile") //nolint:reassign // Needed for tests
			t.Cleanup(func() { variable.ToggleDotFile = dotFiles })              //nolint:reassign // Needed for tests
			for i := range 5 {
				utils.SetupFiles(t, filepath.Join(location, fmt.Sprintf(".hidden%d", i)))
			}

			typeKeys(m, "5", "G", "v", "2", "j")
			typeKeys(m, tt.keys...)
			m.fileModel.UpdateFilePanelsIfNeeded(true)
			typeKeys(m, "j", "5", "j")
			require.Equal(t, 0, m.fileModel.FocusedPanelIndex)
			require.Equal(t, nonePanelFocus, m.focusPanel)
			assert.Equal(t, filepanel.SelectMode, m.getFocusedFilePanel().PanelMode)
			assert.ElementsMatch(t, fileRange(4, 6), selectedNames(m))

			// It still ends like any other range
			typeKeys(m, "y")
			assert.ElementsMatch(t, fileRange(4, 6), fileNames(m.clipboard.GetItems()))
			assertNothingSelected(t, m)
		})
	}
	t.Run("Cancelled sort menu changes nothing", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, true)
		typeKeys(m, "v", "o", "o", "j")
		assert.Equal(t, fileRange(0, 1), selectedNames(m))
	})
	t.Run("Delete ends select mode", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, true)
		typeKeys(m, "v", "j", "R", "d")
		require.True(t, m.notifyModel.IsOpen())
		typeKeys(m, "esc")
		assert.ElementsMatch(t, fileRange(0, 1), selectedNames(m))
		applyMsgs[DeleteOperationMsg](t, m, typeKeys(m, "d", "enter"))
		assertNothingSelected(t, m)
		assert.Equal(t, vimTestFiles-2, m.getFocusedFilePanel().ElemCount())
	})
	t.Run("change_panel_mode from the sidebar", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, true)
		typeKeys(m, "v", "j", "ctrl+s", "m", "ctrl+s", "j")
		assertNothingSelected(t, m)
	})
}

func TestVimSelectionEndsWithDirectoryChange(t *testing.T) {
	for _, modeKey := range []string{"v", "m"} {
		m := vimTestModel(t, vimHotkeys, true)
		typeKeys(m, modeKey, "J")
		require.NotZero(t, m.getFocusedFilePanel().SelectedCount())
		require.NoError(t, m.updateCurrentFilePanelDir(t.TempDir()))
		assertNothingSelected(t, m)
	}
}

func TestVimEscapeOrder(t *testing.T) {
	m := vimTestModel(t, defaultHotkeys, true)
	panel := m.getFocusedFilePanel()
	require.Contains(t, common.Hotkeys.Quit, "esc")

	typeKeys(m, "/", "f", "1", "enter")
	matches := panel.ElemCount()
	require.Less(t, matches, vimTestFiles)
	require.GreaterOrEqual(t, matches, filepanel.ReRenderChunkDivisor, "test needs a list that refreshes with a delay")
	typeKeys(m, "n", "n", "N")
	assert.Equal(t, 1, panel.GetCursor())
	typeKeys(m, "3", "n", "2", "N")
	assert.Equal(t, 2, panel.GetCursor())
	assert.Equal(t, 1, m.fileModel.PanelCount(), "n must not open a panel during a search")
	name := panel.GetFocusedItem().Name

	typeKeys(m, "v", "3", "esc")
	assert.Equal(t, filepanel.SelectMode, panel.PanelMode, "first esc drops the count")
	typeKeys(m, "esc")
	assertNothingSelected(t, m)
	assert.Equal(t, matches, panel.ElemCount())
	typeKeys(m, "esc")
	assert.Empty(t, panel.SearchBar.Value(), "third esc clears the search")
	assert.Equal(t, vimTestFiles, panel.ElemCount())
	assert.Equal(t, name, panel.GetFocusedItem().Name)
	assert.Equal(t, notQuitting, m.modelQuitState)

	typeKeys(m, "n")
	assert.Equal(t, 2, m.fileModel.PanelCount(), "without a search n keeps its hotkey")
	assert.True(t, IsTeaQuit(typeKeys(m, "esc")), "last esc quits")
}

func TestVimKeysOutsideFilePanel(t *testing.T) {
	t.Run("Typing", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, true)
		typeKeys(m, "/", "5", "g", "G", "d", "v")
		assert.Equal(t, "5gGdv", m.getFocusedFilePanel().SearchBar.Value())
		typeKeys(m, "esc", "a", "5", "g", "d")
		assert.Equal(t, "5gd", m.typingModal.textInput.Value())
		typeKeys(m, "esc", "r", "5", "d")
		assert.Equal(t, "f0005d", m.getFocusedFilePanel().Rename.Value())
	})
	t.Run("Other focus", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, true)
		typeKeys(m, "ctrl+s")
		require.Equal(t, sidebarFocus, m.focusPanel)
		typeKeys(m, "d", "d", "v", "5", "G")
		assert.False(t, m.notifyModel.IsOpen())
		assert.Zero(t, m.getFocusedFilePanel().GetCursor())
	})
	t.Run("Multi-character operator keys act at once", func(t *testing.T) {
		m := vimTestModel(t, defaultHotkeys, true)
		typeKeys(m, "ctrl+c")
		assert.Equal(t, fileRange(0, 0), fileNames(m.clipboard.GetItems()))
		typeKeys(m, "3", "ctrl+x")
		assert.Equal(t, fileRange(0, 2), fileNames(m.clipboard.GetItems()))
		typeKeys(m, "2", "ctrl+c")
		assert.Equal(t, fileRange(0, 1), fileNames(m.clipboard.GetItems()))
		typeKeys(m, "3", "delete")
		assert.True(t, m.notifyModel.IsOpen())
		assert.Equal(t, fileRange(0, 2), selectedNames(m))
		typeKeys(m, "esc")
		assertNothingSelected(t, m)
		assert.Zero(t, m.getFocusedFilePanel().GetCursor())
	})
}

func TestVimMotionsOff(t *testing.T) {
	require.False(t, common.Config.VimMotions, "must be off by default")

	t.Run("Default hotkeys", func(t *testing.T) {
		m := vimTestModel(t, defaultHotkeys, false)
		panel := m.getFocusedFilePanel()
		typeKeys(m, "3", "j")
		assert.Equal(t, 1, panel.GetCursor(), "digits are no counts")
		typeKeys(m, "g", "j")
		assert.Equal(t, 2, panel.GetCursor(), "g does not wait for a key")
		typeKeys(m, "g", "g", "G", "M", "ctrl+u", "ctrl+f", "ctrl+b", "d", "d", "y", "y", "V")
		assert.Equal(t, 2, panel.GetCursor())
		assert.Empty(t, m.clipboard.GetItems())
		assertNothingSelected(t, m)

		typeKeys(m, "v", "j")
		assert.Equal(t, filepanel.SelectMode, panel.PanelMode)
		assert.Zero(t, panel.SelectedCount(), "v selects nothing by itself")
		typeKeys(m, "J")
		assert.Equal(t, []string{"f003"}, selectedNames(m))
		applyMsgs[NotifyModalUpdateMsg](t, m, typeKeys(m, "ctrl+d"))
		assert.Equal(t, notify.PermanentDeleteAction, m.notifyModel.GetConfirmAction())
		typeKeys(m, "esc")
		assert.Equal(t, []string{"f003"}, selectedNames(m))
		applyMsgs[NotifyModalUpdateMsg](t, m, typeKeys(m, "ctrl+d"))
		cmd := typeKeys(m, "enter")
		assert.Equal(t, []string{"f003"}, selectedNames(m), "selection stays until the delete is done")
		applyMsgs[DeleteOperationMsg](t, m, cmd)
		assert.Equal(t, filepanel.SelectMode, panel.PanelMode)
		assert.Zero(t, panel.SelectedCount())
		typeKeys(m, "v", "/", "5", "enter", "n")
		assert.Equal(t, 2, m.fileModel.PanelCount(), "n opens a panel during a search")
		typeKeys(m, "H")
		assert.Equal(t, 0, m.fileModel.FocusedPanelIndex)
		typeKeys(m, "v")
		assert.True(t, IsTeaQuit(typeKeys(m, "esc")), "esc quits at once")
	})
	t.Run("Vim hotkeys", func(t *testing.T) {
		m := vimTestModel(t, vimHotkeys, false)
		m.toggleFooter = true
		typeKeys(m, "y")
		assert.Equal(t, fileRange(0, 0), fileNames(m.clipboard.GetItems()))
		applyMsgs[NotifyModalUpdateMsg](t, m, typeKeys(m, "d"))
		assert.True(t, m.notifyModel.IsOpen())
		typeKeys(m, "esc", "v")
		assertNothingSelected(t, m)
		typeKeys(m, "ctrl+d")
		assert.Equal(t, metadataFocus, m.focusPanel)
	})
}
