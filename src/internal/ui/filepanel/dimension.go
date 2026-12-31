package filepanel

import (
	"github.com/yorukot/superfile/src/internal/common"
)

func (m *Model) UpdateDimensions(width, height int) {
	m.SetWidth(width)
	m.SetHeight(height)
}

func (m *Model) SetWidth(width int) {
	if width < MinWidth {
		width = MinWidth
	}
	m.width = width
	m.SearchBar.SetWidth(m.width - common.InnerPadding)
	m.columns = m.makeColumns(common.Config.FilePanelExtraColumns, common.Config.FilePanelNamePercent)
}

func (m *Model) SetHeight(height int) {
	if height < MinHeight {
		height = MinHeight
	}
	m.height = height
	// A taller panel can show a listing that used to need scrolling. The offset kept from
	// that smaller panel would hide the first entries while showing the last ones, so drop
	// it before the cursor is re-anchored.
	if !m.CanScroll() {
		m.renderIndex = 0
	}
	// Adjust scroll if needed
	m.scrollToCursor(m.GetCursor())
}

func (m *Model) GetWidth() int {
	return m.width
}

func (m *Model) GetHeight() int {
	return m.height
}

func (m *Model) GetMainPanelHeight() int {
	return m.height - common.BorderPadding
}

func (m *Model) GetContentWidth() int {
	return m.width - common.BorderPadding
}

func (m *Model) NeedRenderHeaders() bool {
	return common.Config.FilePanelExtraColumns > 0 && len(m.columns) > 1
}

// PanelElementHeight calculates the number of visible elements in content area
func (m *Model) PanelElementHeight() int {
	headerHeight := 0
	if m.NeedRenderHeaders() {
		headerHeight = ColumnHeaderHeight
	}
	return m.GetMainPanelHeight() - contentPadding - headerHeight
}

// CanScroll reports whether the file panel has more elements than it can show at once,
// so moving the cursor actually reveals something new. It is false while the whole
// listing still fits in the panel.
func (m *Model) CanScroll() bool {
	return m.ElemCount() > m.PanelElementHeight()
}
