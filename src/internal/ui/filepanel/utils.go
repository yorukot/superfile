package filepanel

import (
	"errors"
	"io"
	"math"
	"os"
	"strings"
)

func (m *Model) GetCursor() int {
	return m.cursor
}

func (m *Model) GetRenderIndex() int {
	return m.renderIndex
}

func (m *Model) GetFocusedItem() Element {
	return m.GetElementAtIdx(m.GetCursor())
}

func (m *Model) GetElementAtIdx(idx int) Element {
	if idx < 0 || m.ElemCount() <= idx {
		return Element{}
	}
	return m.element[idx]
}

func (m *Model) GetFirstElement() Element {
	return m.GetElementAtIdx(0)
}

func (m *Model) ResetSelected() {
	m.selectOrderCounter = 0
	m.selected = make(map[string]int)
}

// For modification. Make sure to do a nil check
func (m *Model) GetFocusedItemPtr() *Element {
	if m.GetCursor() < 0 || m.ElemCount() <= m.GetCursor() {
		return nil
	}
	return &m.element[m.GetCursor()]
}

// Note : If this is called on an already selected element
// it will make its order last. This is expected behaviour
func (m *Model) SetSelected(location string) {
	m.selectOrderCounter++
	m.selected[location] = m.selectOrderCounter
}

func (m *Model) SetUnSelected(location string) {
	if m.CheckSelected(location) {
		delete(m.selected, location)
	}
}

// UnselectMissing drops selected items that do not exist anymore
func (m *Model) UnselectMissing() {
	for location := range m.selected {
		if _, err := os.Lstat(location); os.IsNotExist(err) {
			delete(m.selected, location)
		}
	}
}

func (m *Model) ToggleSelected(location string) {
	if m.CheckSelected(location) {
		delete(m.selected, location)
		return
	}
	m.SetSelected(location)
}

// Only used in tests, including tests outside this package
func (m *Model) SetSelectedAll(locations []string) {
	for _, location := range locations {
		m.SetSelected(location)
	}
}

func (m *Model) CheckSelected(location string) bool {
	_, isSelected := m.selected[location]
	return isSelected
}

// Returns an unordered list of selected locations
func (m *Model) GetSelectedLocations() []string {
	result := make([]string, 0, len(m.selected))
	for k := range m.selected {
		result = append(result, k)
	}
	return result
}

// Returns an ordered list of selected locations. Order like user see in filepanel.
func (m *Model) GetSelectedLocationsSortedAsVisible() []string {
	if len(m.selected) == 0 {
		return []string{}
	}
	if len(m.selected) == 1 {
		for k := range m.selected {
			return []string{k}
		}
	}
	result := make([]string, 0, len(m.selected))
	for _, el := range m.element {
		if _, ok := m.selected[el.Location]; ok {
			result = append(result, el.Location)
		}
	}
	return result
}

func (m *Model) GetFirstSelectedLocation() string {
	if len(m.selected) == 0 {
		return ""
	}
	result := ""
	minOrder := math.MaxInt
	for location, order := range m.selected {
		if minOrder > order {
			result = location
			minOrder = order
		}
	}
	return result
}

// Select the item where cursor located (only work on select mode)
func (m *Model) SingleItemSelect() {
	if !m.EmptyOrInvalid() {
		m.ToggleSelected(m.GetFocusedItem().Location)
	}
}

func (m *Model) ElemCount() int {
	return len(m.element)
}

func (m *Model) SelectedCount() uint {
	return uint(len(m.selected))
}

func (m *Model) Empty() bool {
	return m.ElemCount() == 0
}

func (m *Model) EmptyOrInvalid() bool {
	return m.Empty() || m.ValidateCursorAndRenderIndex() != nil
}

func (m *Model) ToggleReverseSort() {
	m.SortReversed = !m.SortReversed
}

// SetCursorPosition sets cursor and updates renderIndex accordingly.
// Note: Intended for test utilities only!!!!!
func (m *Model) SetCursorPosition(cursor int) {
	m.scrollToCursor(cursor)
}

func (m *Model) FindElementIndexByName(name string) int {
	for i, elem := range m.element {
		if elem.Name == name {
			return i
		}
	}
	return -1
}

func (m *Model) FindElementIndexByLocation(location string) int {
	for i, elem := range m.element {
		if elem.Location == location {
			return i
		}
	}
	return -1
}

func getChildCount(location string, includeDotFiles bool, maxCount int) (int, error) {
	directory, err := os.Open(location)
	if err != nil {
		return 0, err
	}
	defer directory.Close()

	// If maxCount <= 0, read all entries.
	// Otherwise, read maxCount + 1 to check if there are more entries than maxCount.
	toRead := maxCount
	if maxCount > 0 {
		toRead = maxCount + 1
	}

	entryNames, err := directory.Readdirnames(toRead)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}

	if maxCount > 0 && len(entryNames) > maxCount {
		return -1, nil
	}

	if includeDotFiles {
		return len(entryNames), nil
	}

	count := 0
	for _, entryName := range entryNames {
		if strings.HasPrefix(entryName, ".") {
			continue
		}
		count++
	}

	return count, nil
}
