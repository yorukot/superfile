package common

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every key a legacy terminal sends as one byte, or as ESC plus one byte for
// alt. For each, the validator must accept the binding Bubble Tea reports
// only when that report is stable with a key typed right after it.
func TestValidateSearchToggleHiddenMatchesLegacyDecoder(t *testing.T) {
	var inputs [][]byte
	for b := range 0x80 {
		inputs = append(inputs, []byte{byte(b)}, []byte{0x1b, byte(b)})
	}
	for _, input := range inputs {
		var decoder uv.EventDecoder
		_, alone := decoder.Decode(input)
		key, ok := alone.(uv.KeyPressEvent)
		if !ok {
			continue
		}
		binding := tea.KeyPressMsg(key).Keystroke()
		_, followed := decoder.Decode(append(append([]byte{}, input...), 'j'))
		followedKey, ok := followed.(uv.KeyPressEvent)
		stable := ok && tea.KeyPressMsg(followedKey).Keystroke() == binding

		err := ValidateSearchToggleHidden([]string{binding})
		if !stable {
			require.Error(t, err, "%q from %q is lost when a key follows", binding, input)
		}
		if err == nil {
			assert.NotEmpty(t, key.Mod&^tea.ModShift, "%q from %q has no alt or ctrl", binding, input)
		}
	}
}
