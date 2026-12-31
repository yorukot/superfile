package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateConfigImageRenderer(t *testing.T) {
	// Start from the default config, so that only image_renderer can fail.
	var base ConfigType
	require.NoError(t, populateFromFile("../../superfile_config/config.toml", &base))
	require.NoError(t, ValidateConfig(&base), "the default config should be valid")

	for _, value := range []string{"", "auto", "kitty", "sixel", "ansi", "Sixel"} {
		c := base
		c.ImageRenderer = value
		require.NoError(t, ValidateConfig(&c), "value %q should be valid", value)
	}

	c := base
	c.ImageRenderer = "iterm"
	err := ValidateConfig(&c)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "image_renderer")
}
