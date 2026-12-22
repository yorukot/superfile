package sidebar

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/config/icon"
	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/pkg/utils"
)

func TestPinnedItemRenameUsesStoredNameWithoutVisualIcon(t *testing.T) {
	pinnedMgr, sidebar := sidebarWithPinnedDir(t)
	require.NoError(t, pinnedMgr.Save([]directory{{
		Location: sidebar.directories[0].Location,
		Name:     "project",
	}}))

	sidebar.directories = formDirctorySlice(
		nil,
		getPinnedDirectoriesWithIcon(&pinnedMgr),
		nil,
		[]string{utils.SidebarSectionPinned},
	)
	require.Len(t, sidebar.directories, 1)
	visualIcon := sidebar.directories[0].Icon
	require.NotEmpty(t, visualIcon)

	sidebar.PinnedItemRename()

	assert.True(t, sidebar.renaming)
	assert.Equal(t, "project", sidebar.rename.Value())
	assert.NotContains(t, sidebar.rename.Value(), visualIcon)
	assert.NotContains(t, sidebar.rename.Value(), icon.Space+"project")
}

func TestConfirmSidebarRenameDoesNotPersistVisualIcon(t *testing.T) {
	pinnedMgr, sidebar := sidebarWithPinnedDir(t)
	require.NoError(t, pinnedMgr.Save([]directory{{
		Location: sidebar.directories[0].Location,
		Name:     "project",
	}}))

	sidebar.directories = formDirctorySlice(
		nil,
		getPinnedDirectoriesWithIcon(&pinnedMgr),
		nil,
		[]string{utils.SidebarSectionPinned},
	)
	require.Len(t, sidebar.directories, 1)
	visualIcon := sidebar.directories[0].Icon
	require.NotEmpty(t, visualIcon)

	const replacementName = "renamed-project"

	sidebar.PinnedItemRename()
	sidebar.rename.SetValue(replacementName)
	sidebar.ConfirmSidebarRename()

	pinnedDirs := pinnedMgr.Load()
	require.Len(t, pinnedDirs, 1)
	assert.Equal(t, replacementName, pinnedDirs[0].Name)
	assert.NotContains(t, pinnedDirs[0].Name, visualIcon)
	assert.NotContains(t, pinnedDirs[0].Name, icon.Space+replacementName)
}

func sidebarWithPinnedDir(t *testing.T) (PinnedManager, Model) {
	t.Helper()

	originalNerdfont := common.Config.Nerdfont
	common.Config.Nerdfont = true
	t.Cleanup(func() {
		common.Config.Nerdfont = originalNerdfont
	})

	tempDir := t.TempDir()
	pinnedDir := filepath.Join(tempDir, "project")
	utils.SetupDirectories(t, pinnedDir)

	pinnedMgr := PinnedManager{filePath: filepath.Join(tempDir, "pinned.json")}
	utils.SetupFilesWithData(t, []byte("[]"), pinnedMgr.filePath)

	return pinnedMgr, Model{
		directories: []directory{{
			Location: pinnedDir,
			Name:     "project",
			Section:  utils.SidebarSectionPinned,
		}},
		cursor:    0,
		pinnedMgr: &pinnedMgr,
		sections:  []string{utils.SidebarSectionPinned},
	}
}

func TestCanScroll(t *testing.T) {
	testdata := []struct {
		name        string
		directories []directory
		height      int
		expected    bool
	}{
		{
			name:        "Empty sidebar cannot scroll",
			directories: nil,
			height:      40,
			expected:    false,
		},
		{
			name:        "Every directory fits",
			directories: dirSlice(3),
			height:      40,
			expected:    false,
		},
		{
			name:        "More directories than fit",
			directories: dirSlice(100),
			height:      40,
			expected:    true,
		},
		{
			name:        "A divider costs more height than a directory",
			directories: []directory{homeDividerDir, pinnedDividerDir, diskDividerDir},
			height:      12,
			expected:    true,
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel(0, 0, tt.height, defaultSectionSlice, tt.directories)
			assert.Equal(t, tt.expected, m.CanScroll())
		})
	}
}
