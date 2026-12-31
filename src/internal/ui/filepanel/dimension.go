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
	rows := m.GetMainPanelHeight() - contentPadding - headerHeight
	// Leave at least one row for navigating files in very short panels.
	if m.hiddenCount > 0 && rows > 1 {
		rows--
	}
	return rows
}
