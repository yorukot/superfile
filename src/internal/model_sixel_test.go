package internal

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/internal/ui/filemodel"
	"github.com/yorukot/superfile/src/internal/ui/sortmodel"
	filepreview "github.com/yorukot/superfile/src/pkg/file_preview"
)

// setSixelTestConfig forces the Sixel renderer with Windows Terminal's cell
// size, and sets the layout options that move the preview panel.
func setSixelTestConfig(t *testing.T, sidebarWidth int, previewBorder bool) {
	t.Helper()
	t.Setenv("WT_SESSION", "test")
	c := &common.Config
	oldRenderer, oldShow, oldWidth := c.ImageRenderer, c.ShowImagePreview, c.FilePreviewWidth
	oldSidebar, oldBorder := c.SidebarWidth, c.EnableFilePreviewBorder
	t.Cleanup(func() {
		c.ImageRenderer, c.ShowImagePreview, c.FilePreviewWidth = oldRenderer, oldShow, oldWidth
		c.SidebarWidth, c.EnableFilePreviewBorder = oldSidebar, oldBorder
	})
	common.Config.ImageRenderer = common.ImageRendererSixel
	common.Config.ShowImagePreview = true
	common.Config.FilePreviewWidth = 0
	common.Config.SidebarWidth = sidebarWidth
	common.Config.EnableFilePreviewBorder = previewBorder
}

// newSixelPreviewModel returns a model whose preview shows a Sixel image.
func newSixelPreviewModel(t *testing.T) *model {
	t.Helper()
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "image.png"))
	require.NoError(t, err)
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for y := range 200 {
		for x := range 300 {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	require.NoError(t, png.Encode(f, img))
	require.NoError(t, f.Close())

	m := defaultTestModelWithFilePreview(dir)
	TeaUpdate(m, m.fileModel.GetFilePreviewCmd(true)())
	require.NotNil(t, m.fileModel.FilePreview.GetSixel(), "the preview should show a Sixel image")
	return m
}

var cursorPositionRe = regexp.MustCompile(`\x1b\[(\d+);(\d+)H`)

// drawPosition runs the Sixel draw and returns the 0-based screen cell where
// the image's top-left corner is drawn.
func drawPosition(t *testing.T, m *model) (int, int) {
	t.Helper()
	m.fileModel.InvalidateSixel()
	tick := m.fileModel.SyncSixel(m.isPreviewCovered())
	require.NotNil(t, tick, "a draw should be scheduled")
	drawMsg, ok := tick().(filemodel.SixelDrawMsg)
	require.True(t, ok)
	rawCmd := m.fileModel.HandleSixelDraw(drawMsg)
	require.NotNil(t, rawCmd, "the draw should not be dropped")
	raw, ok := rawCmd().(tea.RawMsg)
	require.True(t, ok)

	match := cursorPositionRe.FindStringSubmatch(fmt.Sprint(raw.Msg))
	require.NotNil(t, match, "the draw should move the cursor")
	row, err := strconv.Atoi(match[1])
	require.NoError(t, err)
	col, err := strconv.Atoi(match[2])
	require.NoError(t, err)
	return col - 1, row - 1
}

// markerPositions returns, for each screen row containing Sixel marker
// cells, the 0-based column of the first one and how many there are.
func markerPositions(view string) map[int][2]int {
	positions := map[int][2]int{}
	for row, line := range strings.Split(view, "\n") {
		plain := ansi.Strip(line)
		idx := strings.IndexAny(plain, filepreview.SixelMarker+filepreview.SixelMarkerAlt)
		if idx < 0 {
			continue
		}
		count := strings.Count(plain, filepreview.SixelMarker) + strings.Count(plain, filepreview.SixelMarkerAlt)
		positions[row] = [2]int{ansi.StringWidth(plain[:idx]), count}
	}
	return positions
}

// The image must be drawn exactly over the marker cells that the view puts
// on screen, with and without the sidebar and the preview border.
func TestSixelDrawnOverMarkerCells(t *testing.T) {
	for _, sidebarWidth := range []int{0, 20} {
		for _, border := range []bool{false, true} {
			t.Run(fmt.Sprintf("sidebar=%d,border=%v", sidebarWidth, border), func(t *testing.T) {
				setSixelTestConfig(t, sidebarWidth, border)
				m := newSixelPreviewModel(t)
				img := m.fileModel.FilePreview.GetSixel()

				x, y := drawPosition(t, m)
				markers := markerPositions(m.viewContent())

				require.Len(t, markers, img.Rows, "one row of marker cells per image row")
				for row := y; row < y+img.Rows; row++ {
					require.Contains(t, markers, row, "marker cells expected on screen row %d", row)
					assert.Equal(t, [2]int{x, img.Cols}, markers[row],
						"row %d: marker cells should start at the image's column and span its width", row)
				}
			})
		}
	}
}

// isPreviewCovered must be true whenever updateRenderForOverlay draws over
// the screen, or the image would stay visible on top of the overlay.
func TestIsPreviewCoveredForEveryOverlay(t *testing.T) {
	overlays := []struct {
		name string
		open func(m *model)
	}{
		{"error", func(m *model) { m.spfError.Open() }},
		{"help menu", func(m *model) { m.helpMenu.Open() }},
		{"prompt", func(m *model) { m.promptModal.Open(false) }},
		{"zoxide", func(m *model) { m.zoxideModal.Open() }},
		{"sort", func(m *model) { m.sortModal.Open(sortmodel.SortKind(0)) }},
		{"first use", func(m *model) { m.firstUse = true }},
		{"typing", func(m *model) { m.typingModal.open = true }},
		{"notify", func(m *model) { m.notifyModel.Open() }},
	}

	m := defaultTestModel(t.TempDir())
	base := m.mainComponentsRender()
	require.Equal(t, base, m.updateRenderForOverlay(base), "no overlay is open")
	require.False(t, m.isPreviewCovered())

	for _, tt := range overlays {
		t.Run(tt.name, func(t *testing.T) {
			m := defaultTestModel(t.TempDir())
			tt.open(m)
			base := m.mainComponentsRender()
			require.NotEqual(t, base, m.updateRenderForOverlay(base), "the overlay should be drawn")
			assert.True(t, m.isPreviewCovered())
		})
	}
}
