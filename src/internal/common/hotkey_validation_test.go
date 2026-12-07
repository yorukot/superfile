package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateSearchToggleHiddenAccepts(t *testing.T) {
	for _, bindings := range [][]string{
		{"alt+.", ""},
		{"alt+.", "ctrl+n"},
		{"ctrl+f1", ""},
		{"ctrl+j", ""},
		{"ctrl+h", ""},
		{"ctrl+space", ""},
		{"ctrl+]", ""},
		{"alt+shift+a", ""},
		{"ctrl+alt+a", ""},
		{"alt+space", ""},
		{"alt+enter", ""},
		{"alt+tab", ""},
		{"shift+up", ""},
		{"shift+f5", ""},
		{"alt+!", ""},
		{"shift+tab", ""},
		{"", ""},
	} {
		assert.NoError(t, ValidateSearchToggleHidden(bindings), "%v", bindings)
	}
}

func TestValidateSearchToggleHiddenRejects(t *testing.T) {
	for _, binding := range []string{
		"a", ".", "f1",
		"ctrl+alt+", "ctrl", "alt+ctrl",
		"ctrl+.", "ctrl+alt+.", "ctrl+1",
		"shift+a", "shift+.", "shift+space",
		"ctrl+i", "ctrl+m", "ctrl+[", "ctrl+?", "ctrl+@",
		"ctrl+enter", "ctrl+tab", "ctrl+esc", "ctrl+backspace",
		"ctrl+shift+a",
		"super+x", "meta+x", "hyper+x",
		"alt+A", "Ctrl+n",
		"alt+ctrl+a", "shift+alt+a", "alt+alt+x", "ctrl+ctrl+n",
		"alt+shift+1", "alt+shift+.",
		"alt+shift+,", "alt+shift+space", "ctrl+alt+shift+1",
		"alt+esc", "alt+[", "alt+]", "alt+_", "alt+^", "alt+shift+o", "alt+shift+p", "alt+shift+x",
		"shift+enter", "shift+esc", "shift+backspace",
		"alt+spcae", "ctrl+f99",
	} {
		assert.Error(t, ValidateSearchToggleHidden([]string{"alt+.", binding}), binding)
	}
}

func TestValidateSearchToggleHiddenNamesTheProblem(t *testing.T) {
	for binding, reason := range map[string]string{
		"Ctrl+n":      `"Ctrl" is not a modifier`,
		"alt+A":       "lower case",
		"ctrl+m":      "as enter",
		"ctrl+enter":  "as enter",
		"shift+a":     "types into the search query",
		"ctrl+.":      "Use alt+.",
		"alt+ctrl+a":  `write it as "ctrl+alt+a"`,
		"alt+spcae":   `"spcae" is not a key`,
		"alt+shift+1": "shifted character",
		"shift+enter": "as enter",
	} {
		err := ValidateSearchToggleHidden([]string{binding})
		require.Error(t, err, binding)
		assert.Contains(t, err.Error(), reason, binding)
	}
}
