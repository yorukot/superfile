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
	} {
		assert.Error(t, ValidateSearchToggleHidden([]string{"alt+.", binding}), binding)
	}
}

func TestValidateSearchToggleHiddenNamesTheProblem(t *testing.T) {
	for binding, reason := range map[string]string{
		"Ctrl+n":     `"Ctrl" is not a modifier`,
		"alt+A":      "lower case",
		"ctrl+m":     "as enter",
		"ctrl+enter": "as enter",
		"shift+a":    "types into the search query",
		"ctrl+.":     "Use alt+.",
	} {
		err := ValidateSearchToggleHidden([]string{binding})
		require.Error(t, err, binding)
		assert.Contains(t, err.Error(), reason, binding)
	}
}
