package filepanel

import (
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/rendering"
	"github.com/yorukot/superfile/src/pkg/utils"
)

func renderEntries(t *testing.T, panel *Model) string {
	t.Helper()
	cfg := rendering.DefaultRendererConfig(panel.GetMainPanelHeight()-contentPadding, panel.GetContentWidth())
	r, err := rendering.NewRenderer(cfg)
	require.NoError(t, err)
	panel.renderFileEntries(r)
	return ansi.Strip(r.Render())
}

func TestHiddenFileHint(t *testing.T) {
	oldKeys := common.Hotkeys.ToggleDotFile
	t.Cleanup(func() { common.Hotkeys.ToggleDotFile = oldKeys })
	common.Hotkeys.ToggleDotFile = []string{"ctrl+h", ""}

	dir := t.TempDir()
	panel := testModel(0, 0, 0, BrowserMode, nil)
	panel.SearchBar = textinput.New()
	panel.Location = dir
	panel.UpdateDimensions(60, 12)
	render := func(showHidden bool) string {
		panel.UpdateElementsIfNeeded(true, showHidden)
		return renderEntries(t, &panel)
	}

	assert.NotContains(t, render(false), "hidden file")
	utils.SetupFilesWithData(t, nil, filepath.Join(dir, ".env"))
	assert.Contains(t, render(false), "+1 hidden file (press ctrl+h to show)")
	panel.SetWidth(MinWidth)
	assert.Contains(t, render(false), "+1 hidden file")
	assert.NotContains(t, render(false), "press")
	panel.SetWidth(60)
	assert.True(t, panel.Empty())
	assert.Nil(t, panel.GetFocusedItemPtr())

	utils.SetupDirectories(t, filepath.Join(dir, ".git"))
	utils.SetupFilesWithData(t, nil, filepath.Join(dir, "visible"))
	out := render(false)
	require.Contains(t, out, "visible")
	require.Contains(t, out, "+2 hidden files (press ctrl+h to show)")
	assert.Greater(t, strings.Index(out, "+2 hidden"), strings.Index(out, "visible"))
	panel.ListDown()
	assert.Equal(t, 0, panel.GetCursor())
	panel.SelectAllItem()
	assert.Equal(t, uint(1), panel.SelectedCount())

	assert.NotContains(t, render(true), "hidden file")
	assert.Equal(t, 3, panel.ElemCount())
	panel.SearchBar.SetValue("env")
	panel.SearchBar.Focus()
	assert.Equal(t, "+1 hidden file", strings.TrimSpace(render(false)))
	panel.SearchBar.Blur()
	assert.Contains(t, render(false), "+1 hidden file (press ctrl+h to show)")
	panel.SearchBar.SetValue("visible")
	assert.NotContains(t, render(false), "hidden file")
}

func TestHiddenFileHintScrolling(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		utils.SetupFilesWithData(t, nil, filepath.Join(dir, name))
	}
	panel := testModel(0, 0, 0, BrowserMode, nil)
	panel.Location = dir
	panel.UpdateDimensions(40, MinHeight+1)
	panel.UpdateElementsIfNeeded(true, false)
	panel.ListDown()
	utils.SetupFiles(t, filepath.Join(dir, ".env"))
	panel.UpdateElementsIfNeeded(true, false)
	assert.Equal(t, 1, panel.GetCursor())
	assert.Contains(t, renderEntries(t, &panel), "b.txt")
	panel.ListDown()
	out := renderEntries(t, &panel)
	assert.Contains(t, out, "c.txt")
	assert.Contains(t, out, "+1 hidden file")
	require.NoError(t, panel.ValidateCursorAndRenderIndex())

	panel.SetHeight(MinHeight)
	assert.Contains(t, renderEntries(t, &panel), "c.txt")
	require.NoError(t, panel.ValidateCursorAndRenderIndex())
}
