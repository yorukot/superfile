package common

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Symbols whose ctrl combo has its own control byte that Bubble Tea decodes
// back to the combo. Other symbols have none, or share one (ctrlKeyArrival).
const ctrlSymbolsDelivered = `\]^_`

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
		return errors.New("use a combo with alt or ctrl, such as alt+. or ctrl+n")
	}
	if key == "" || isHotkeyModifier(key) {
		return errors.New("add a key after the modifiers")
	}
	for _, mod := range mods {
		switch {
		case !isHotkeyModifier(mod):
			return fmt.Errorf("%q is not a modifier", mod)
		case mod == "super" || mod == "meta" || mod == "hyper":
			return fmt.Errorf("most terminals don't send %s", mod)
		}
	}
	if key != strings.ToLower(key) {
		return errors.New("write the key in lower case")
	}
	ctrl, alt, shift := slices.Contains(mods, "ctrl"), slices.Contains(mods, "alt"), slices.Contains(mods, "shift")
	single := len([]rune(key)) == 1
	switch {
	case !ctrl && !alt && (single || key == "space"):
		return errors.New("shift with a character types into the search query. Use alt or ctrl")
	case !ctrl:
		return nil
	case ctrlKeyArrival(key) != "":
		return fmt.Errorf("terminals send ctrl+%s as %s", key, ctrlKeyArrival(key))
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

func isHotkeyModifier(s string) bool {
	switch s {
	case "ctrl", "alt", "shift", "super", "meta", "hyper":
		return true
	}
	return false
}

// What Bubble Tea reports for ctrl+<key> when the control byte is shared
// with another key, or "" when ctrl+<key> arrives as itself.
func ctrlKeyArrival(key string) string {
	switch key {
	case "i", "tab":
		return "tab"
	case "m", "enter":
		return "enter"
	case "[", "esc":
		return "esc"
	case "?", "backspace":
		return "backspace"
	case "@":
		return "ctrl+space"
	}
	return ""
}

func isASCIILetter(key string) bool {
	return len(key) == 1 && key[0] >= 'a' && key[0] <= 'z'
}
