package common

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Modifiers a hotkey string can name. Only ctrl, alt and shift reach the app
// without the Kitty keyboard protocol.
var hotkeyModifiers = []string{"ctrl", "alt", "shift", "super", "meta", "hyper"} //nolint:gochecknoglobals // static list

// Symbols that keep their own key code with ctrl. Bubble Tea decodes the
// control byte of each other symbol as another key. See ctrlKeyArrivals.
const ctrlSymbolsDelivered = `\]^_`

// What Bubble Tea reports for ctrl+<key> when the control byte is shared with another key.
var ctrlKeyArrivals = map[string]string{ //nolint:gochecknoglobals // static lookup
	"i":         "tab",
	"m":         "enter",
	"[":         "esc",
	"@":         "ctrl+space",
	"?":         "backspace",
	"enter":     "enter",
	"tab":       "tab",
	"esc":       "esc",
	"backspace": "backspace",
}

// ValidateSearchToggleHidden returns an error naming the first binding that
// recursive search can't receive as a toggle. Empty bindings are skipped.
func ValidateSearchToggleHidden(bindings []string) error {
	for _, binding := range bindings {
		if binding == "" {
			continue
		}
		if err := searchToggleHiddenProblem(binding); err != nil {
			return fmt.Errorf("%q is invalid: %w", binding, err)
		}
	}
	return nil
}

func searchToggleHiddenProblem(binding string) error {
	parts := strings.Split(binding, "+")
	mods, key := parts[:len(parts)-1], parts[len(parts)-1]
	if len(mods) == 0 {
		return errors.New("use a combo with alt or ctrl, such as alt+.")
	}
	if key == "" || slices.Contains(hotkeyModifiers, key) {
		return errors.New("add a key after the modifiers")
	}
	if key != strings.ToLower(key) {
		return fmt.Errorf("write the key in lower case, adding shift+ for capitals: shift+%s", strings.ToLower(key))
	}
	for _, mod := range mods {
		switch {
		case !slices.Contains(hotkeyModifiers, mod):
			return fmt.Errorf("%q is not a modifier", mod)
		case mod == "super" || mod == "meta" || mod == "hyper":
			return fmt.Errorf("most terminals don't send %s", mod)
		}
	}
	ctrl, alt, shift := slices.Contains(mods, "ctrl"), slices.Contains(mods, "alt"), slices.Contains(mods, "shift")
	single := len([]rune(key)) == 1
	switch {
	case !ctrl && !alt && (single || key == "space"):
		return errors.New("shift with a character types into the search query. Use alt or ctrl")
	case !ctrl:
		return nil
	case ctrlKeyArrivals[key] != "":
		return fmt.Errorf("terminals send ctrl+%s as %s", key, ctrlKeyArrivals[key])
	case !single:
		return nil
	case shift:
		return fmt.Errorf("terminals send ctrl+shift+%s as ctrl+%s", key, key)
	case isASCIILetter(key) || strings.Contains(ctrlSymbolsDelivered, key):
		return nil
	default:
		return fmt.Errorf("terminals don't send ctrl+%s. Use alt+%s", key, key)
	}
}

func isASCIILetter(key string) bool {
	return len(key) == 1 && key[0] >= 'a' && key[0] <= 'z'
}
