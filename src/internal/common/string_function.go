package common

import (
	"errors"
	"fmt"
	"image/color"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yorukot/superfile/src/pkg/utils"
)

// Size calculation constants
const (
	KilobyteSize      = 1000 // SI decimal unit
	KibibyteSize      = 1024 // Binary unit
	DefaultBufferSize = 1024 // Default buffer size for string operations
	NonBreakingSpace  = 0xa0 // Unicode non-breaking space
	EscapeChar        = 0x1b // ANSI escape character
	ASCIIMax          = 0x7f // Maximum ASCII character value
)

// TODO: This has a bug. Remove its usage. Remove all custom truncation
// And audit and evaluate any problem
// The logic truncates to maxChars - len(tails) first, then checks if truncation occurred. This means:
// - "Hello" with maxChars=5 gets truncated to 2 chars (5-3=2), producing "He..."
// - "Hello" with maxChars=6 gets truncated to 3 chars (6-3=3), producing "Hel..."
// Both cases are wrong - "Hello" fits within 5 and 6 characters, so it shouldn't be truncated at all.
func TruncateText(text string, maxChars int, tails string) string {
	truncatedText := ansi.Truncate(text, maxChars-len(tails), "")
	if text != truncatedText {
		return truncatedText + tails
	}

	return text
}

func TruncateTextBeginning(text string, maxChars int, tails string) string {
	if ansi.StringWidth(text) <= maxChars {
		return text
	}

	truncatedRunes := []rune(text)

	truncatedWidth := ansi.StringWidth(string(truncatedRunes))

	for truncatedWidth > maxChars {
		truncatedRunes = truncatedRunes[1:]
		truncatedWidth = ansi.StringWidth(string(truncatedRunes))
	}

	if len(truncatedRunes) > len(tails) {
		truncatedRunes = append([]rune(tails), truncatedRunes[len(tails):]...)
	}

	return string(truncatedRunes)
}

func TruncateMiddleText(text string, maxChars int, tails string) string {
	// Slice by rune, not by byte: text[:n] indexes bytes, which splits
	// multi-byte UTF-8 runes in half and emits invalid UTF-8. See
	// TruncateTextBeginning in this file for the same []rune pattern.
	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}

	//nolint:mnd // standard halving for center truncation (subtract tails rune count)
	halfEllipsisLength := (maxChars - utf8.RuneCountInString(tails)) / 2
	if halfEllipsisLength < 0 {
		halfEllipsisLength = 0
	}
	// TODO : Use ansi.Substring to correctly handle ANSI escape codes
	return string(runes[:halfEllipsisLength]) + tails + string(runes[len(runes)-halfEllipsisLength:])
}

func FilePanelItemRenderWithIcon(
	name string,
	width int,
	isDir bool,
	isLink bool,
	isSelected bool,
	bgColor color.Color,
) string {
	style := GetElementIcon(name, isDir, isLink, Config.Nerdfont)
	iconData := style.Icon + " "
	filenameWidth := width - ansi.StringWidth(iconData)
	if filenameWidth <= 0 {
		// This should never happen, unless there is extremely low size or programming bug
		slog.Debug("Too low width for rendering file name", "width", width, "filenameWidth", filenameWidth)
		return ""
	}
	return StringColorRender(lipgloss.Color(style.Color), bgColor).
		Background(bgColor).Render(iconData) +
		FilePanelItemRender(name, filenameWidth, isSelected, bgColor, lipgloss.Left)
}
func FilePanelItemRender(data string,
	width int,
	isSelected bool,
	bgColor color.Color,
	alignment lipgloss.Position,
) string {
	outputData := ansi.Truncate(data, width, "...")
	style := FilePanelStyle
	if isSelected {
		style = FilePanelItemSelectedStyle
	}
	return style.Background(bgColor).Width(width).Align(alignment).Render(outputData)
}

func ClipboardPrettierName(name string, width int, isDir bool, isLink bool, isSelected bool) string {
	style := GetElementIcon(filepath.Base(name), isDir, isLink, Config.Nerdfont)
	if isSelected {
		return StringColorRender(lipgloss.Color(style.Color), FooterBGColor).
			Background(FooterBGColor).
			Render(style.Icon+" ") +
			FilePanelItemSelectedStyle.Render(TruncateTextBeginning(name, width, "..."))
	}
	return StringColorRender(lipgloss.Color(style.Color), FooterBGColor).
		Background(FooterBGColor).
		Render(style.Icon+" ") +
		FilePanelStyle.Render(TruncateTextBeginning(name, width, "..."))
}

func FileNameWithoutExtension(fileName string) string {
	if fileName == "" {
		return ""
	}
	dir := filepath.Dir(fileName)
	if dir == "." { // file name don't contains any directory
		dir = ""
	}
	fileNameOnly := filepath.Base(fileName)
	for {
		pos := strings.LastIndexByte(fileNameOnly, '.')
		if pos <= 0 {
			break
		}
		fileNameOnly = fileNameOnly[:pos]
	}
	if dir == "" {
		return fileNameOnly
	}
	return filepath.Join(dir, fileNameOnly)
}

func unitsDec() [7]string {
	return [...]string{"B", "kB", "MB", "GB", "TB", "PB", "EB"}
}

func unitsBin() [7]string {
	return [...]string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
}

func formatSizeInternal(size int64, power int, unitlist [7]string) string {
	if size == 0 {
		return "0 B"
	}
	unitIndex := int(math.Floor(math.Log(float64(size)) / math.Log(float64(power))))
	if unitIndex == 0 {
		return fmt.Sprintf("%d %s", size, unitlist[unitIndex])
	}
	adjustedSize := float64(size) / math.Pow(float64(power), float64(unitIndex))
	// %.2f can round adjustedSize up to or past the next unit boundary (e.g.
	// 1023.999 KiB formats as "1024.00 KiB"). When that happens, advance to the
	// next unit and re-divide so the value is shown in the larger unit
	// ("1.00 MiB") instead. math.Round matches the rounding direction of %.2f
	// here, so the bump fires exactly when the formatted value would reach power.
	if unitIndex < len(unitlist)-1 && math.Round(adjustedSize*100)/100 >= float64(power) {
		unitIndex++
		adjustedSize = float64(size) / math.Pow(float64(power), float64(unitIndex))
	}
	return fmt.Sprintf("%.2f %s", adjustedSize, unitlist[unitIndex])
}

func FormatFileSize(size int64) string {
	units := unitsBin()
	power := KibibyteSize
	if Config.FileSizeUseSI {
		units = unitsDec()
		power = KilobyteSize
	}
	return formatSizeInternal(size, power, units)
}

func GetHelpMenuHotkeyString(hotkeys []string) string {
	var hotkey strings.Builder
	for i, key := range hotkeys {
		if key == "" {
			continue
		}
		if i != 0 {
			hotkey.WriteString(" | ")
		}
		if key == " " {
			key = "space"
		}
		hotkey.WriteString(key)
	}
	return hotkey.String()
}

// Separated this out out for easy testing.
// atEOF indicates whether buffer is a complete trailing slice of the input
// (true EOF). Incomplete UTF-8 at the end is allowed when atEOF is false
// (fixed-size reads may truncate a multi-byte rune), but rejected at EOF.
func IsBufferPrintable(buffer []byte, atEOF bool) bool {
	i := 0
	for i < len(buffer) {
		if !utf8.FullRune(buffer[i:]) {
			return !atEOF
		}
		r, n := utf8.DecodeRune(buffer[i:])
		if r == utf8.RuneError && n == 1 {
			return false
		}
		// Allow UTF-8 BOM (U+FEFF); unicode.IsPrint/IsSpace reject it.
		if r != '\uFEFF' && !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			return false
		}
		i += n
	}
	return true
}

// IsExtensionExtractable checks if a string is a valid compressed archive file extension.
func IsExtensionExtractable(ext string) bool {
	// Extensions based on the types that package: `xtractr` `ExtractFile` function handles.
	validExtensions := map[string]struct{}{
		".zip":     {},
		".bz":      {},
		".gz":      {},
		".iso":     {},
		".rar":     {},
		".7z":      {},
		".tar":     {},
		".tar.gz":  {},
		".tar.bz2": {},
	}
	_, exists := validExtensions[strings.ToLower(ext)]
	return exists
}

// Check file is text file or not
func IsTextFile(filename string) (bool, error) {
	file, err := os.Open(filename)
	if err != nil {
		return false, err
	}
	defer file.Close()

	buffer := make([]byte, DefaultBufferSize)
	cnt, err := io.ReadFull(file, buffer)
	switch {
	case err == nil:
		// Full buffer filled; peek one byte to distinguish exact-size EOF
		// from a mid-file truncation of a multi-byte UTF-8 sequence.
		var extra [1]byte
		n, err2 := file.Read(extra[:])
		if err2 != nil && !errors.Is(err2, io.EOF) {
			return false, err2
		}
		return IsBufferPrintable(buffer, n == 0), nil
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return IsBufferPrintable(buffer[:cnt], true), nil
	default:
		return false, err
	}
}

// Although some characters like `\x0b`(vertical tab) are printable,
// previewing them breaks the layout.
// So, among the "non-graphic" printable characters, we only need \n and \t
// Space and NBSP are already considered graphic by unicode.
// Allow Any rune that is above ASCII control characters range 0x7f
// for valid unicodes like nerdfont \uf410 \U000f0868
// Also allow \x0b that is for escape sequences
// This function should better not be broken into multiple functions
func MakePrintableWithEscCheck(line string, allowEsc bool) string { //nolint: gocognit // See above
	var sb strings.Builder
	// where the current line starts in sb, so we can measure the column for tabs

	lastSegmentStart := 0

	for _, r := range line {
		if r == utf8.RuneError {
			continue
		}
		// It needs to be handled separately since considered a space,
		// It is multi-byte in UTF-8, But it has zero display width
		if r == NonBreakingSpace {
			sb.WriteRune(r)
			continue
		}
		// \t is zero-width, expand it to the next tab stop based on current column
		if r == '\t' {
			newSegmentSize := ansi.StringWidth(sb.String()[lastSegmentStart:])
			sb.WriteString(strings.Repeat(" ", utils.TabWidth-newSegmentSize%utils.TabWidth))
			lastSegmentStart = sb.Len()
			continue
		}
		if r == EscapeChar {
			if allowEsc {
				sb.WriteRune(r)
			}
			continue
		}
		if r > ASCIIMax {
			if unicode.IsSpace(r) && utf8.RuneLen(r) > 1 {
				// See https://github.com/charmbracelet/x/issues/466
				// Space chacters spanning more than one bytes are not handled well by
				// ansi.Wrap(), and so lipgloss.Render() has issues
				r = ' '
			}
			sb.WriteRune(r)
			continue
		}
		if r == rune('\n') {
			sb.WriteRune(r)
			lastSegmentStart = sb.Len()
		}
		if unicode.IsGraphic(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func MakePrintable(line string) string {
	// We assume default behaviour of allowing ESC is not  a problem
	// If you disallow ESC, then you would see ansi codes afer \x1b and it will look ugly
	// But thats only for files with that kind of data, and its rare.
	// And yazi does it too.
	// We will keep it false only if it can cause a rendering problem
	return MakePrintableWithEscCheck(line, true)
}
