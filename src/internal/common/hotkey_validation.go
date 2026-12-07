package common

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Symbols whose ctrl combo has its own control byte that Bubble Tea decodes
// back to the combo. Other symbols have none, or share one (ctrlKeyArrival).
const ctrlSymbolsDelivered = `\]^_`

const (
	keyEnter     = "enter"
	keyTab       = "tab"
	keyEsc       = "esc"
	keyBackspace = "backspace"
	keySpace     = "space"
)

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
	if err := checkHotkeyShape(mods, key); err != nil {
		return err
	}
	if canonical := canonicalHotkey(mods, key); canonical != binding {
		return fmt.Errorf("write it as %q, with modifiers in the order ctrl, alt, shift", canonical)
	}
	ctrl, alt, shift := slices.Contains(mods, "ctrl"), slices.Contains(mods, "alt"), slices.Contains(mods, "shift")
	single := utf8.RuneCountInString(key) == 1
	switch {
	case shift && single && !unicode.IsLetter([]rune(key)[0]):
		return fmt.Errorf("terminals send shift+%s as its shifted character. Bind that character instead", key)
	case !ctrl && !alt && (single || key == keySpace):
		return errors.New("shift with a character types into the search query. Use alt or ctrl")
	case shift && shiftLostOn(key):
		return fmt.Errorf("terminals send shift+%s as %s", key, key)
	case alt && !ctrl && escapeIntroducer(key, shift):
		return fmt.Errorf("alt+%s starts a terminal escape sequence, so a key typed right after it is lost",
			hotkeyChar(key, shift))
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

func checkHotkeyShape(mods []string, key string) error {
	for _, mod := range mods {
		switch {
		case !isHotkeyModifier(mod):
			return fmt.Errorf("%q is not a modifier", mod)
		case mod == "super" || mod == "meta" || mod == "hyper":
			return fmt.Errorf("most terminals don't send %s", mod)
		}
	}
	switch {
	case key == "" || isHotkeyModifier(key):
		return errors.New("add a key after the modifiers")
	case key != strings.ToLower(key):
		return errors.New("write the key in lower case")
	case utf8.RuneCountInString(key) > 1 && !isNamedKey(key):
		return fmt.Errorf("%q is not a key", key)
	}
	return nil
}

// Builds the string Bubble Tea's Keystroke reports for these modifiers and key.
func canonicalHotkey(mods []string, key string) string {
	var builder strings.Builder
	for _, mod := range []string{"ctrl", "alt", "shift"} {
		if slices.Contains(mods, mod) {
			builder.WriteString(mod + "+")
		}
	}
	builder.WriteString(key)
	return builder.String()
}

func isHotkeyModifier(s string) bool {
	switch s {
	case "ctrl", "alt", "shift", "super", "meta", "hyper":
		return true
	}
	return false
}

// Key names Bubble Tea's Keystroke reports for keys a legacy terminal sends.
func isNamedKey(key string) bool {
	switch key {
	case keyEnter, keyTab, keyBackspace, keyEsc, keySpace,
		"up", "down", "left", "right", "insert", "delete",
		"pgup", "pgdown", "home", "end":
		return true
	}
	var n int
	_, err := fmt.Sscanf(key, "f%d", &n)
	return err == nil && key == fmt.Sprintf("f%d", n) && n >= 1 && n <= 20
}

// Reports keys a legacy terminal sends as one byte, which carries no shift.
func shiftLostOn(key string) bool {
	switch key {
	case keyEnter, keyEsc, keyBackspace, keySpace:
		return true
	}
	return false
}

// Reports whether alt+key sends ESC followed by ESC or by a byte that opens
// a CSI, OSC, DCS, APC, PM, SOS or SS3 sequence in Bubble Tea's decoder.
func escapeIntroducer(key string, shift bool) bool {
	switch hotkeyChar(key, shift) {
	case keyEsc, "[", "]", "_", "^", "O", "P", "X":
		return true
	}
	return false
}

// The character a terminal sends for key, upper case when shifted.
func hotkeyChar(key string, shift bool) string {
	if shift {
		return strings.ToUpper(key)
	}
	return key
}

// What Bubble Tea reports for ctrl+<key> when the control byte is shared
// with another key, or "" when ctrl+<key> arrives as itself.
func ctrlKeyArrival(key string) string {
	switch key {
	case "i", keyTab:
		return keyTab
	case "m", keyEnter:
		return keyEnter
	case "[", keyEsc:
		return keyEsc
	case "?", keyBackspace:
		return keyBackspace
	case "@":
		return "ctrl+space"
	}
	return ""
}

func isASCIILetter(key string) bool {
	return len(key) == 1 && key[0] >= 'a' && key[0] <= 'z'
}
