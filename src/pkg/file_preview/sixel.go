package filepreview

import (
	"bytes"
	"fmt"
	"image"
	"log/slog"
	"math"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/sixel"
	"github.com/disintegration/imaging"

	"github.com/yorukot/superfile/src/internal/common"
)

// Sixel images are drawn in pixels at the cursor position, outside of the
// cell buffer that Bubble Tea renders. To make them work with it:
//
//   - The view reserves the image's area with marker cells: an invisible
//     character that differs from a plain space. Whenever anything else is
//     shown there (text, another image, an overlay), those cells change, so the
//     renderer rewrites them, and the terminal erases the image pixels under
//     rewritten cells. No explicit erase sequence is needed.
//   - The image itself is sent separately via tea.Raw, a short delay after the
//     frame containing the marker cells, because Bubble Tea flushes raw output
//     before each frame. See SixelPlacement.

const (
	// SixelMarker is the character for the cells under a Sixel image.
	SixelMarker = "⠀" // BRAILLE PATTERN BLANK
	// SixelMarkerAlt is used for every other image, so that the cells of one
	// image never look identical to the cells of the next one, and every cell
	// is rewritten (erasing the previous image) before the next is drawn.
	SixelMarkerAlt = " " // NO-BREAK SPACE

	// Windows Terminal maps Sixel images onto a virtual 10x20 pixel cell,
	// whatever the font size.
	windowsTerminalPixelsPerColumn = 10
	windowsTerminalPixelsPerRow    = 20

	// Sixel DCS parameters: P1 is the pixel aspect ratio (0 = default 2:1, which
	// raster attributes override), P2 = 1 leaves pixels not set by the image
	// unchanged, so transparent areas show the cell background.
	sixelAspectDefault  = 0
	sixelTransparentBG  = 1
	sixelGridSizeUnused = 0
)

// SixelImage is an encoded Sixel image laid out inside a preview area.
type SixelImage struct {
	// DCS is the complete Sixel device control string.
	DCS string
	// OffsetX and OffsetY are the image's top-left cell inside the content area.
	OffsetX int
	OffsetY int
	// Cols and Rows are the image's size in cells.
	Cols int
	Rows int
}

// Placement returns the raw sequence that draws the image with its top-left
// cell at the given 0-based screen position of the content area's top-left
// cell. The cursor is saved and restored so the renderer's idea of the cursor
// position stays correct.
func (s *SixelImage) Placement(originX, originY int) string {
	return ansi.SaveCursor +
		ansi.CursorPosition(originX+s.OffsetX+1, originY+s.OffsetY+1) +
		s.DCS +
		ansi.RestoreCursor
}

// sixelSupported is true once the terminal has reported Sixel support in its
// reply to a primary device attributes (DA1) query. Written from the Bubble
// Tea event loop and read by preview goroutines.
var sixelSupported atomic.Bool //nolint:gochecknoglobals // a property of the terminal, like isKittyCapable's environment

// da1SixelAttribute is the DA1 attribute that means Sixel graphics.
const da1SixelAttribute = 4

// isSixelCapable reports whether the terminal is known to support Sixel:
// it is a Sixel candidate and it reported Sixel support in its DA1 reply.
func isSixelCapable() bool {
	return isSixelCandidate() && sixelSupported.Load()
}

// isSixelCandidate reports whether the terminal may support Sixel, before
// asking it. Only Windows Terminal is detected for now; other terminals can
// use the image_renderer config option.
//
// WT_SESSION is set by every Windows Terminal version, including those
// before 1.22 without Sixel, so the terminal is also asked (see
// ShouldQuerySixelSupport). WT_SESSION is also inherited by everything
// started from a Windows Terminal tab. A program that inherits it may answer
// the query itself (and say no), but a multiplexer or another terminal
// (which sets TERM_PROGRAM; Windows Terminal doesn't) may answer for Windows
// Terminal and still not pass Sixel through, so it is ignored there.
func isSixelCandidate() bool {
	if !isWindowsTerminal() {
		return false
	}
	for _, env := range []string{"TERM_PROGRAM", "TMUX", "STY", "ZELLIJ"} {
		if os.Getenv(env) != "" {
			return false
		}
	}
	return true
}

// ShouldQuerySixelSupport reports whether the image renderer is detected
// automatically and depends on the terminal's answer to a DA1 query
// (ansi.RequestPrimaryDeviceAttributes). Until the answer arrives, Sixel is
// not used.
func ShouldQuerySixelSupport() bool {
	return isAutoRenderer(common.Config.ImageRenderer) && !isKittyCapable() && isSixelCandidate()
}

// SetSixelSupport records the attributes from the terminal's DA1 reply. It
// returns true if Sixel just became available, so the preview should be
// rendered again.
func SetSixelSupport(attrs []int) bool {
	supported := slices.Contains(attrs, da1SixelAttribute)
	wasSupported := sixelSupported.Swap(supported)
	slog.Debug("Terminal primary device attributes", "attrs", attrs, "sixel", supported)
	return supported && !wasSupported
}

func isWindowsTerminal() bool {
	return os.Getenv("WT_SESSION") != ""
}

// sixelCellSize returns the pixel size of a cell for Sixel images.
func (p *ImagePreviewer) sixelCellSize() TerminalCellSize {
	if isWindowsTerminal() {
		return TerminalCellSize{
			PixelsPerColumn: windowsTerminalPixelsPerColumn,
			PixelsPerRow:    windowsTerminalPixelsPerRow,
		}
	}
	return p.terminalCap.GetTerminalCellSize()
}

// renderWithSixel encodes img as Sixel, sized to fit in maxWidth x maxHeight
// cells. It returns the cell block to show in the view (spaces, with marker
// cells where the image goes) and the encoded image.
func (p *ImagePreviewer) renderWithSixel(img image.Image, maxWidth, maxHeight int) (string, *SixelImage, error) {
	if maxWidth <= 0 || maxHeight <= 0 {
		return "", nil, fmt.Errorf("dimensions must be positive (maxWidth=%d, maxHeight=%d)", maxWidth, maxHeight)
	}

	cellSize := p.sixelCellSize()
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return "", nil, fmt.Errorf("image has no pixels (%dx%d)", bounds.Dx(), bounds.Dy())
	}
	// Keep the image off the area's last row. After drawing an image, the
	// terminal moves the cursor to the line below it, and scrolls the whole
	// screen if there isn't one: the preview can reach the bottom of the screen
	// (no footer, no border). The image is centred in the full area, so the
	// last row is always left blank.
	imageMaxHeight := maxHeight
	if imageMaxHeight > 1 {
		imageMaxHeight--
	}
	width, height, cols, rows := fitImageInPixels(bounds.Dx(), bounds.Dy(), maxWidth, imageMaxHeight, cellSize)

	// Resize, not Fit: Fit never enlarges, and a small image would then sit in
	// the top-left corner of its cells instead of filling them.
	scaled := imaging.Resize(img, width, height, imaging.Lanczos)

	var payload bytes.Buffer
	if err := (&sixel.Encoder{}).Encode(&payload, scaled); err != nil {
		return "", nil, fmt.Errorf("failed to encode sixel: %w", err)
	}

	result := &SixelImage{
		DCS:     ansi.SixelGraphics(sixelAspectDefault, sixelTransparentBG, sixelGridSizeUnused, payload.Bytes()),
		OffsetX: (maxWidth - cols) / common.CenterDivisor,
		OffsetY: (maxHeight - rows) / common.CenterDivisor,
		Cols:    cols,
		Rows:    rows,
	}
	return buildSixelBlock(result, maxWidth, maxHeight), result, nil
}

// buildSixelBlock builds a maxWidth x maxHeight block of spaces with marker
// cells where the image goes.
func buildSixelBlock(s *SixelImage, maxWidth, maxHeight int) string {
	blankLine := strings.Repeat(" ", maxWidth)
	imageLine := strings.Repeat(" ", s.OffsetX) + strings.Repeat(SixelMarker, s.Cols) +
		strings.Repeat(" ", maxWidth-s.OffsetX-s.Cols)

	lines := make([]string, maxHeight)
	for i := range lines {
		if i >= s.OffsetY && i < s.OffsetY+s.Rows {
			lines[i] = imageLine
		} else {
			lines[i] = blankLine
		}
	}
	return strings.Join(lines, "\n")
}

// fitImageInPixels returns the largest pixel size, within maxWidth x maxHeight
// cells, that keeps the image's aspect ratio, and the cells it covers. Only
// the last column and row of cells can be partly empty.
func fitImageInPixels(imgWidth, imgHeight, maxWidth, maxHeight int,
	cellSize TerminalCellSize) (int, int, int, int) {
	areaWidth := maxWidth * cellSize.PixelsPerColumn
	areaHeight := maxHeight * cellSize.PixelsPerRow
	scale := min(float64(areaWidth)/float64(imgWidth), float64(areaHeight)/float64(imgHeight))

	width := max(1, min(int(math.Round(float64(imgWidth)*scale)), areaWidth))
	height := max(1, min(int(math.Round(float64(imgHeight)*scale)), areaHeight))
	cols := (width + cellSize.PixelsPerColumn - 1) / cellSize.PixelsPerColumn
	rows := (height + cellSize.PixelsPerRow - 1) / cellSize.PixelsPerRow
	return width, height, cols, rows
}

// fitImageInCells returns the largest cell size, within maxWidth x maxHeight,
// that keeps the image's aspect ratio.
func fitImageInCells(imgWidth, imgHeight, maxWidth, maxHeight int, cellSize TerminalCellSize) (int, int) {
	imgRatio := float64(imgWidth) / float64(imgHeight)
	areaRatio := float64(maxWidth*cellSize.PixelsPerColumn) / float64(maxHeight*cellSize.PixelsPerRow)

	var cols, rows int
	if imgRatio > areaRatio {
		cols = maxWidth
		rows = int(float64(cols*cellSize.PixelsPerColumn) / imgRatio / float64(cellSize.PixelsPerRow))
	} else {
		rows = maxHeight
		cols = int(float64(rows*cellSize.PixelsPerRow) * imgRatio / float64(cellSize.PixelsPerColumn))
	}
	return max(1, min(cols, maxWidth)), max(1, min(rows, maxHeight))
}
