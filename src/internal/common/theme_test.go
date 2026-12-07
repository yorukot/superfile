package common

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBundledThemesSetSearchModeHighlight(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "superfile_config", "theme", "*.toml"))
	require.NoError(t, err)
	require.NotEmpty(t, paths)

	for _, path := range paths {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var theme ThemeType
		require.NoError(t, toml.Unmarshal(data, &theme))
		assert.NotEmpty(t, theme.SearchModeHighlight, "%s has no search_mode_highlight", filepath.Base(path))
	}
}
