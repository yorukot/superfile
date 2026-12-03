package filepreview

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/internal/common"
)

func newTestImage(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 128, A: 255})
		}
	}
	return img
}

func TestSelectRenderer(t *testing.T) {
	tests := []struct {
		name         string
		config       string
		kittyCapable bool
		sixelCapable bool
		want         ImageRenderer
	}{
		{"auto prefers kitty", "", true, true, RendererKitty},
		{"auto uses sixel without kitty", "auto", false, true, RendererSixel},
		{"auto falls back to ansi", "", false, false, RendererANSI},
		{"forced sixel", "sixel", true, false, RendererSixel},
		{"forced kitty", "kitty", false, true, RendererKitty},
		{"forced ansi", "ansi", true, true, RendererANSI},
		{"config is case insensitive", "SIXEL", false, false, RendererSixel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, selectRenderer(tt.config, tt.kittyCapable, tt.sixelCapable))
		})
	}
}

// clearTerminalEnv unsets the environment variables used to detect the
// terminal, so tests don't depend on the terminal running them.
func clearTerminalEnv(t *testing.T) {
	t.Helper()
	for _, env := range []string{"WT_SESSION", "TERM", "TERM_PROGRAM", "TMUX", "STY", "ZELLIJ"} {
		t.Setenv(env, "")
	}
}

// resetSixelSupport forgets any DA1 reply recorded by an earlier test.
func resetSixelSupport(t *testing.T) {
	t.Helper()
	sixelSupported.Store(false)
	t.Cleanup(func() { sixelSupported.Store(false) })
}

func TestIsSixelCandidate(t *testing.T) {
	clearTerminalEnv(t)

	assert.False(t, isSixelCandidate())
	t.Setenv("WT_SESSION", "0f6a2a1e-0000-0000-0000-000000000000")
	assert.True(t, isSixelCandidate())

	// WT_SESSION is inherited by multiplexers and terminals started from
	// Windows Terminal, which may not pass Sixel through.
	for _, env := range []string{"TERM_PROGRAM", "TMUX", "STY", "ZELLIJ"} {
		t.Run(env, func(t *testing.T) {
			t.Setenv(env, "set")
			assert.False(t, isSixelCandidate())
		})
	}
}

func TestSixelSupportFromDA1(t *testing.T) {
	clearTerminalEnv(t)
	resetSixelSupport(t)
	t.Setenv("WT_SESSION", "test")

	assert.False(t, isSixelCapable(), "no Sixel before the terminal answers")

	// Windows Terminal 1.25's reply includes 4 (Sixel).
	assert.True(t, SetSixelSupport([]int{61, 4, 6, 7, 14, 21, 22}), "Sixel just became available")
	assert.True(t, isSixelCapable())
	assert.False(t, SetSixelSupport([]int{61, 4, 6}), "no change, no need to render again")

	// Older Windows Terminal versions, or a program that inherited
	// WT_SESSION, answer without 4.
	assert.False(t, SetSixelSupport([]int{61, 6, 7, 22}))
	assert.False(t, isSixelCapable())

	// A reply with Sixel doesn't count when the terminal isn't a candidate.
	SetSixelSupport([]int{61, 4})
	t.Setenv("TMUX", "set")
	assert.False(t, isSixelCapable())
}

func TestShouldQuerySixelSupport(t *testing.T) {
	oldRenderer := common.Config.ImageRenderer
	t.Cleanup(func() { common.Config.ImageRenderer = oldRenderer })

	tests := []struct {
		name   string
		config string
		env    map[string]string
		want   bool
	}{
		{"auto in Windows Terminal", "auto", map[string]string{"WT_SESSION": "x"}, true},
		{"empty config means auto", "", map[string]string{"WT_SESSION": "x"}, true},
		{"not Windows Terminal", "auto", nil, false},
		{"Sixel forced by config", "sixel", map[string]string{"WT_SESSION": "x"}, false},
		{"ANSI forced by config", "ansi", map[string]string{"WT_SESSION": "x"}, false},
		{"Kitty terminal", "auto", map[string]string{"WT_SESSION": "x", "TERM": "xterm-kitty"}, false},
		{"inside tmux", "auto", map[string]string{"WT_SESSION": "x", "TMUX": "x"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearTerminalEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			common.Config.ImageRenderer = tt.config
			assert.Equal(t, tt.want, ShouldQuerySixelSupport())
		})
	}
}

func TestFitImageInCells(t *testing.T) {
	cell := TerminalCellSize{PixelsPerColumn: 10, PixelsPerRow: 20}
	tests := []struct {
		name                   string
		imgW, imgH, maxW, maxH int
		wantCols, wantRows     int
	}{
		{"wide image limited by width", 800, 400, 60, 30, 60, 15},
		{"tall image limited by height", 300, 700, 60, 30, 25, 30},
		{"tiny area never returns zero", 1000, 1, 5, 5, 5, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cols, rows := fitImageInCells(tt.imgW, tt.imgH, tt.maxW, tt.maxH, cell)
			assert.Equal(t, tt.wantCols, cols, "cols")
			assert.Equal(t, tt.wantRows, rows, "rows")
		})
	}
}

func TestRenderWithSixel(t *testing.T) {
	t.Setenv("WT_SESSION", "test") // use Windows Terminal's 10x20 cell
	p := NewImagePreviewer()

	block, img, err := p.renderWithSixel(newTestImage(800, 400), 60, 30)
	require.NoError(t, err)

	assert.Equal(t, 60, img.Cols)
	assert.Equal(t, 15, img.Rows)
	assert.Equal(t, 0, img.OffsetX)
	assert.Equal(t, 7, img.OffsetY)
	assert.True(t, strings.HasPrefix(img.DCS, "\x1bP0;1q"), "DCS should start with the Sixel introducer")
	assert.True(t, strings.HasSuffix(img.DCS, "\x1b\\"), "DCS should end with ST")

	lines := strings.Split(block, "\n")
	require.Len(t, lines, 30)
	for i, line := range lines {
		assert.Equal(t, 60, ansi.StringWidth(line), "line %d width", i)
		markers := strings.Count(line, SixelMarker)
		if i >= img.OffsetY && i < img.OffsetY+img.Rows {
			assert.Equal(t, img.Cols, markers, "line %d should be marker cells", i)
		} else {
			assert.Zero(t, markers, "line %d should be blank", i)
		}
	}

	_, _, err = p.renderWithSixel(newTestImage(10, 10), 0, 10)
	assert.Error(t, err)
}

// After drawing an image, the terminal moves the cursor below it, and scrolls
// the screen if the image ended on the last row. The preview can reach the
// bottom of the screen, so the image must never cover the area's last row.
func TestRenderWithSixelKeepsLastRowFree(t *testing.T) {
	t.Setenv("WT_SESSION", "test") // use Windows Terminal's 10x20 cell
	p := NewImagePreviewer()
	for _, maxHeight := range []int{2, 3, 7, 30, 41} {
		for _, size := range [][2]int{{200, 1400}, {300, 700}, {1920, 1080}, {16, 16}, {1000, 3}} {
			_, img, err := p.renderWithSixel(newTestImage(size[0], size[1]), 60, maxHeight)
			require.NoError(t, err)
			assert.Less(t, img.OffsetY+img.Rows, maxHeight, "%v in 60x%d", size, maxHeight)
		}
	}
}

func TestRenderWithSixelFillsArea(t *testing.T) {
	t.Setenv("WT_SESSION", "test") // use Windows Terminal's 10x20 cell
	p := NewImagePreviewer()
	tests := []struct {
		name               string
		imgW, imgH         int
		wantCols, wantRows int
		wantRaster         string
	}{
		{"small image is enlarged", 100, 50, 60, 15, "\"1;1;600;300"},
		{"partial last row is kept", 1920, 1080, 60, 17, "\"1;1;600;338"},
		{"tall image leaves the last row free", 300, 700, 25, 29, "\"1;1;249;580"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, img, err := p.renderWithSixel(newTestImage(tt.imgW, tt.imgH), 60, 30)
			require.NoError(t, err)
			assert.Equal(t, tt.wantCols, img.Cols, "cols")
			assert.Equal(t, tt.wantRows, img.Rows, "rows")
			assert.Equal(t, (60-tt.wantCols)/2, img.OffsetX, "centred horizontally")
			assert.Equal(t, (30-tt.wantRows)/2, img.OffsetY, "centred vertically")
			assert.Contains(t, img.DCS, tt.wantRaster, "image is scaled to fill its cells")
		})
	}
}

func TestSixelPlacement(t *testing.T) {
	img := &SixelImage{DCS: "<dcs>", OffsetX: 3, OffsetY: 7}
	// Content origin (70, 1) + offset (3, 7) = 0-based (73, 8) = 1-based (74, 9)
	assert.Equal(t, ansi.SaveCursor+"\x1b[9;74H<dcs>"+ansi.RestoreCursor, img.Placement(70, 1))
}

func TestImagePreviewSixelUsesCache(t *testing.T) {
	t.Setenv("WT_SESSION", "test")
	oldRenderer := common.Config.ImageRenderer
	common.Config.ImageRenderer = "sixel"
	t.Cleanup(func() { common.Config.ImageRenderer = oldRenderer })

	path := filepath.Join(t.TempDir(), "image.png")
	f, err := os.Create(path)
	require.NoError(t, err)
	require.NoError(t, png.Encode(f, newTestImage(200, 100)))
	require.NoError(t, f.Close())

	p := NewImagePreviewer()
	first, err := p.ImagePreview(path, 40, 20, "#000000", 0)
	require.NoError(t, err)
	require.NotNil(t, first.Sixel)
	assert.Empty(t, first.RawTransmit)
	assert.Contains(t, first.Render, SixelMarker)

	second, err := p.ImagePreview(path, 40, 20, "#000000", 0)
	require.NoError(t, err)
	assert.Same(t, first.Sixel, second.Sixel, "second call should come from the cache")
	assert.Equal(t, first.Render, second.Render)

	assert.Empty(t, p.GetKittyClearRaw(), "no Kitty clear when Sixel is selected")
}
