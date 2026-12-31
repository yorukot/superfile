package filepanel

import (
	"fmt"
)

func (m *Model) scrollToCursor(cursor int) {
	if cursor < 0 || cursor >= m.ElemCount() {
		return
	}
	m.cursor = cursor

	// Modify renderIndex if needed
	renderCount := m.PanelElementHeight()
	if m.cursor < m.renderIndex {
		// Due to size change, when last element is selected, we might have
		// empty space (renderIndex ... ElemCount()-1 spans less then renderCount)
		// Even with >0 renderIndex
		m.renderIndex = m.cursor
	} else if m.cursor > m.renderIndex+renderCount-1 {
		m.renderIndex = m.cursor - renderCount + 1
	}
}

func (m *Model) moveCursorBy(delta int) {
	if m.Empty() {
		return
	}
	// Wrap cursor
	cursor := (m.cursor + delta + m.ElemCount()) % m.ElemCount()
	m.scrollToCursor(cursor)
}

func (m *Model) pageScrollBy(delta int) {
	if m.Empty() {
		return
	}
	cursor := m.cursor + delta
	if cursor < 0 {
		cursor = 0
	} else if cursor >= m.ElemCount() {
		cursor = m.ElemCount() - 1
	}
	m.scrollToCursor(cursor)
}

// Control file panel list up
func (m *Model) ListUp() {
	m.moveCursorBy(-1)
}

// Control file panel list down
func (m *Model) ListDown() {
	m.moveCursorBy(1)
}

func (m *Model) PgUp() {
	m.pageScrollBy(-m.getPageScrollSize())
}

func (m *Model) PgDown() {
	m.pageScrollBy(m.getPageScrollSize())
}

// ListTop moves the cursor to the first item without wrapping.
func (m *Model) ListTop() {
	if !m.Empty() {
		m.scrollToCursor(0)
	}
}

// ListBottom moves the cursor to the last item without wrapping.
func (m *Model) ListBottom() {
	if !m.Empty() {
		m.scrollToCursor(m.ElemCount() - 1)
	}
}

// Handles the action of selecting an item in the file panel upwards. (only work on select mode)
// This basically just toggles the "selected" status of element that is pointed by the cursor
// and then moves the cursor up
// TODO : Add unit tests for ItemSelectUp and singleItemSelect
func (m *Model) ItemSelectUp() {
	m.SingleItemSelect()
	m.ListUp()
}

// Handles the action of selecting an item in the file panel downwards. (only work on select mode)
func (m *Model) ItemSelectDown() {
	m.SingleItemSelect()
	m.ListDown()
}

// Applies targetFile cursor positioning, if configured for the panel.
func (m *Model) applyTargetFileCursor() {
	idx := m.FindElementIndexByName(m.TargetFile)
	if idx != -1 {
		m.scrollToCursor(idx)
	}
	m.TargetFile = ""
}

func (m *Model) ValidateCursorAndRenderIndex() error {
	if m.cursor < 0 || m.ElemCount() <= m.cursor {
		return fmt.Errorf("invalid cursor : %d, element count : %d", m.cursor, m.ElemCount())
	}
	renderCount := m.PanelElementHeight()
	if (m.cursor < m.renderIndex) || (m.cursor > m.renderIndex+renderCount-1) {
		return fmt.Errorf("invalid renderIndex : %d, cursor : %d, renderCount : %d",
			m.renderIndex, m.cursor, renderCount)
	}
	return nil
}
