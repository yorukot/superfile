package internal

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/filepanel"
)

// #1752: the wheel walked the cursor round a listing that already fit on screen, so a
// trackpad (many tiny events per second) looked like endless scrolling and the up/down
// keys then had to undo that walk.
func TestWheelDoesNotMoveCursorWhenListingFits(t *testing.T) {
	dir := t.TempDir()
	// Fewer entries than the panel can show, so there is nothing to scroll to.
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644))
	}

	m := defaultTestModel(dir)
	panel := m.getFocusedFilePanel()
	require.Equal(t, nonePanelFocus, m.focusPanel, "precondition: file panel focused")
	require.Less(t, panel.ElemCount(), panel.PanelElementHeight(), "precondition: listing fits")
	startCursor := panel.GetCursor()

	wheelMainAction("wheeldown", m)
	assert.Equal(t, startCursor, panel.GetCursor(), "wheel down must not move the cursor of a listing that fits")

	wheelMainAction("wheelup", m)
	assert.Equal(t, startCursor, panel.GetCursor(), "wheel up must not move the cursor of a listing that fits")
}

func TestWheelMovesCursorWhenListingOverflows(t *testing.T) {
	dir := t.TempDir()
	// More entries than the panel can show, so scrolling reveals something new.
	for i := range 60 {
		name := filepath.Join(dir, "file-"+string(rune('a'+i%26))+string(rune('0'+i/26))+".txt")
		require.NoError(t, os.WriteFile(name, []byte("x"), 0o644))
	}

	m := defaultTestModel(dir)
	panel := m.getFocusedFilePanel()
	require.Equal(t, nonePanelFocus, m.focusPanel, "precondition: file panel focused")
	require.Greater(t, panel.ElemCount(), panel.PanelElementHeight(), "precondition: listing overflows")
	require.Equal(t, 0, panel.GetCursor(), "precondition: cursor starts at the top")

	wheelMainAction("wheeldown", m)
	assert.NotEqual(t, 0, panel.GetCursor(), "wheel down must move the cursor in an overflowing listing")
}

// A panel the wheel does not handle leaves the file panel untouched, rather than running a
// nil action.
func TestWheelLeavesFilePanelAloneWhenAnotherPanelIsFocused(t *testing.T) {
	dir := t.TempDir()
	for i := range 60 {
		name := filepath.Join(dir, "file-"+string(rune('a'+i%26))+string(rune('0'+i/26))+".txt")
		require.NoError(t, os.WriteFile(name, []byte("x"), 0o644))
	}

	m := defaultTestModel(dir)
	require.Greater(t, m.getFocusedFilePanel().ElemCount(), m.getFocusedFilePanel().PanelElementHeight(),
		"precondition: the file panel itself could scroll")

	// An empty process bar has nothing to scroll, so the wheel must not fall through to it.
	m.focusPanel = processBarFocus
	require.False(t, m.processBarModel.CanScroll(), "precondition: empty process bar cannot scroll")
	startCursor := m.getFocusedFilePanel().GetCursor()

	wheelMainAction("wheeldown", m)
	assert.Equal(t, startCursor, m.getFocusedFilePanel().GetCursor(),
		"a wheel event on a process bar with nothing to scroll must not move the file panel cursor")
}

// Growing a panel until its whole listing fits must clear the scroll offset kept from the
// smaller panel. Otherwise the earlier entries stay hidden above the viewport while the
// wheel, now correctly disabled, cannot bring them back (#1752 follow-up).
func TestResizeThatFitsEverythingResetsScrollOffset(t *testing.T) {
	dir := t.TempDir()
	for i := range 40 {
		name := filepath.Join(dir, "file-"+string(rune('a'+i%26))+string(rune('0'+i/26))+".txt")
		require.NoError(t, os.WriteFile(name, []byte("x"), 0o644))
	}

	m := defaultTestModel(dir)
	panel := m.getFocusedFilePanel()

	// Start in a short panel and scroll to the bottom, so the offset is non-zero.
	panel.UpdateDimensions(common.FilePanelWidthUnit, common.MinimumHeight)
	TeaUpdate(m, tea.WindowSizeMsg{Width: DefaultTestModelWidth, Height: common.MinimumHeight})
	scrollToEnd(t, panel)

	// Now the terminal grows enough to show everything.
	TeaUpdate(m, tea.WindowSizeMsg{Width: DefaultTestModelWidth, Height: 200})

	require.False(t, panel.CanScroll(), "precondition: the grown panel shows the whole listing")
	assert.Equal(t, 0, panel.GetRenderIndex(),
		"a panel that shows everything must render from the first entry")
}

// scrollToEnd moves the cursor to the last entry, which pushes the viewport offset down.
func scrollToEnd(t *testing.T, panel *filepanel.Model) {
	t.Helper()
	for panel.GetCursor() < panel.ElemCount()-1 {
		panel.ListDown()
	}
	require.Positive(t, panel.GetRenderIndex(), "precondition: scrolling to the end moved the viewport")
}
