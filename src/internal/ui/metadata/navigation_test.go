package metadata

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/yorukot/superfile/src/internal/common"
)

func TestPgUpDown(t *testing.T) {
	tenItems := Metadata{
		data: make([][2]string, 10),
	}
	testdata := []struct {
		name                string
		m                   Model
		pageScrollSize      int // value forced into common.Config.PageScrollSize
		pageDown            bool
		expectedRenderIndex int
	}{
		{
			name:                "Page down from top",
			m:                   Model{metadata: tenItems, renderIndex: 0},
			pageScrollSize:      3,
			pageDown:            true,
			expectedRenderIndex: 3,
		},
		{
			name:                "Page down near end wraps around",
			m:                   Model{metadata: tenItems, renderIndex: 8},
			pageScrollSize:      3,
			pageDown:            true,
			expectedRenderIndex: 1, // (8 + 3) % 10
		},
		{
			name:                "Page up from middle",
			m:                   Model{metadata: tenItems, renderIndex: 5},
			pageScrollSize:      3,
			pageDown:            false,
			expectedRenderIndex: 2,
		},
		{
			name:                "Page up near beginning wraps around",
			m:                   Model{metadata: tenItems, renderIndex: 1},
			pageScrollSize:      3,
			pageDown:            false,
			expectedRenderIndex: 8, // (1 - 3 + 10) % 10
		},
		{
			name:                "Page down on empty panel stays put",
			m:                   Model{metadata: Metadata{data: nil}, renderIndex: 0},
			pageScrollSize:      3,
			pageDown:            true,
			expectedRenderIndex: 0,
		},
		{
			name:                "Falls back to visible height when config unset",
			m:                   Model{metadata: tenItems, renderIndex: 0, height: 5},
			pageScrollSize:      0, // borderSize is 2 -> page size becomes 5 - 2 = 3
			pageDown:            true,
			expectedRenderIndex: 3,
		},
	}

	origPageScrollSize := common.Config.PageScrollSize
	t.Cleanup(func() { common.Config.PageScrollSize = origPageScrollSize })

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			common.Config.PageScrollSize = tt.pageScrollSize
			if tt.pageDown {
				tt.m.PgDown()
			} else {
				tt.m.PgUp()
			}
			assert.Equal(t, tt.expectedRenderIndex, tt.m.renderIndex)
		})
	}
}

func TestCanScroll(t *testing.T) {
	testdata := []struct {
		name     string
		m        Model
		expected bool
	}{
		{
			name:     "Empty panel cannot scroll",
			m:        Model{height: 10},
			expected: false,
		},
		{
			name:     "Every row fits",
			m:        Model{metadata: Metadata{data: make([][2]string, 3)}, height: 10},
			expected: false,
		},
		{
			name:     "Exactly as many rows as fit",
			m:        Model{metadata: Metadata{data: make([][2]string, 8)}, height: 10},
			expected: false,
		},
		{
			name:     "More rows than fit",
			m:        Model{metadata: Metadata{data: make([][2]string, 9)}, height: 10},
			expected: true,
		},
		{
			name:     "Tiny panel still scrolls a single row",
			m:        Model{metadata: Metadata{data: make([][2]string, 2)}, height: 2},
			expected: true,
		},
	}

	for _, tt := range testdata {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.m.CanScroll())
		})
	}
}

func TestResizeThatFitsEverythingResetsScrollOffset(t *testing.T) {
	m := Model{
		metadata:    Metadata{data: make([][2]string, 10)},
		renderIndex: 5,
		height:      4,
	}
	assert.True(t, m.CanScroll())

	m.SetDimensions(80, 20)

	assert.False(t, m.CanScroll())
	assert.Equal(t, 0, m.renderIndex)
}
