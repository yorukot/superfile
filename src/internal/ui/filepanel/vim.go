package filepanel

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/yorukot/superfile/src/internal/common"
)

const maxVimCount = 99_999

// vimCommand is a half-typed Vim command, like the "2d3" of "2d3j"
type vimCommand struct {
	opCount  int    // count before the operator, 0 if none
	operator string // key of the operator that waits for a motion
	count    int    // count before the motion, 0 if none
	g        bool   // first g of gg
}

// HandleVimKey returns false if key is not part of a Vim command and keeps its usual meaning.
// If key completes an operator, the items are selected, and the caller has to run the
// returned operator key on them.
func (m *Model) HandleVimKey(key string) (string, bool) {
	cmd := m.vimCmd
	m.vimCmd = vimCommand{}

	switch {
	case key == "esc":
		return "", cmd != (vimCommand{}) || m.vimEscape()
	case cmd.g && key != "g":
		return "", true
	case cmd.g:
		key = "gg"
	case key == "g":
		cmd.g = true
		m.vimCmd = cmd
		return "", true
	case len(key) == 1 && (key >= "1" && key <= "9" || key == "0" && cmd.count > 0):
		cmd.count = min(cmd.count*10+int(key[0]-'0'), maxVimCount)
		m.vimCmd = cmd
		return "", true
	}

	if cmd.operator != "" {
		return m.completeVimOperator(cmd, key), true
	}

	target, isMotion := m.vimMotion(key, cmd.count)
	switch {
	case isMotion:
		m.vimMove(key, cmd.count, target)
	case key == "v" || key == "V":
		if m.visualAnchor != "" {
			m.LeaveSelectMode()
		} else if !m.Empty() {
			m.startVisual()
		}
	case (m.visualAnchor != "" || m.rangeFrozen) && actsOnItems(key):
		return key, true
	case m.PanelMode == BrowserMode && isVimOperator(key):
		m.vimCmd = vimCommand{opCount: cmd.count, operator: key}
	case m.PanelMode == BrowserMode && actsOnItems(key):
		// Takes a count but no motion, like x in Vim
		if m.Empty() {
			return "", true
		}
		m.selectOperatorRange(m.clampToElements(m.cursor + max(1, cmd.count) - 1))
		return key, true
	case slices.Contains(slices.Concat(common.Hotkeys.Confirm, common.Hotkeys.FilePanelSelectAllItem), key):
		// These keys change the selection by hand
		m.FreezeRange()
		return "", false
	default:
		return "", false
	}
	return "", true
}

// EndVimSelection drops the selection after an operation has taken its items.
// If it was a range, the cursor goes to its first item and select mode ends, like in Vim.
func (m *Model) EndVimSelection() {
	if m.visualAnchor == "" && !m.rangeFrozen {
		m.ResetSelected()
		return
	}
	// The anchor or the whole range can be gone from the list by now
	first := slices.IndexFunc(m.element, func(item Element) bool { return m.CheckSelected(item.Location) })
	if first != -1 {
		m.scrollToCursor(first)
	}
	m.LeaveSelectMode()
}

// CancelVimOperator undoes the selection and cursor movement of an operator like 3dd.
// Any other selection stays.
func (m *Model) CancelVimOperator() {
	if !m.rangeByOperator {
		return
	}
	if anchor := m.FindElementIndexByLocation(m.visualAnchor); anchor != -1 {
		m.scrollToCursor(anchor)
	}
	m.LeaveSelectMode()
}

// FreezeRange keeps the items of a range selected, but the range doesn't follow the cursor anymore.
// Needed when the list changes its order, because the cursor then lands on another item.
func (m *Model) FreezeRange() {
	if m.visualAnchor != "" {
		m.visualAnchor = ""
		m.rangeFrozen = true
	}
}

func (m *Model) LeaveSelectMode() {
	m.forgetRange()
	m.ResetSelected()
	m.PanelMode = BrowserMode
}

// ExpireElements makes the next update reload the elements. Otherwise large directories
// keep the old ones for some time.
func (m *Model) ExpireElements() {
	m.LastTimeGetElement = time.Time{}
}

// vimEscape returns false if there was neither a selection nor a search to leave
func (m *Model) vimEscape() bool {
	switch {
	case m.PanelMode == SelectMode:
		m.LeaveSelectMode()
	case m.SearchBar.Value() != "":
		m.TargetFile = m.GetFocusedItem().Name
		m.SearchBar.SetValue("")
		m.ExpireElements()
	default:
		return false
	}
	return true
}

// completeVimOperator selects the items from the cursor to where the motion in key leads.
// It returns the operator, or an empty string if there is nothing to run it on.
func (m *Model) completeVimOperator(cmd vimCommand, key string) string {
	count := cmd.count
	if cmd.opCount > 0 {
		count = min(cmd.opCount*max(1, count), maxVimCount)
	}
	target, ok := m.vimMotion(key, count)
	if key == cmd.operator {
		target, ok = m.cursor+max(1, count)-1, true
	}
	end := m.clampToElements(target)
	// A motion that can't move at all fails, like yj on the last item
	if !ok || m.Empty() || (target != end && end == m.cursor) {
		return ""
	}
	m.selectOperatorRange(end)
	return cmd.operator
}

func (m *Model) selectOperatorRange(end int) {
	m.startVisual()
	m.rangeByOperator = true
	m.selectRangeTo(end)
	m.scrollToCursor(min(end, m.cursor))
}

// forgetRange turns a range into a usual selection
func (m *Model) forgetRange() {
	m.visualAnchor = ""
	m.rangeByOperator = false
	m.rangeFrozen = false
}

func (m *Model) startVisual() {
	m.forgetRange()
	m.PanelMode = SelectMode
	m.visualAnchor = m.GetFocusedItem().Location
	m.selectRangeTo(m.cursor)
}

func (m *Model) selectRangeTo(end int) {
	if m.Empty() {
		return
	}
	start := m.FindElementIndexByLocation(m.visualAnchor)
	if start == -1 {
		// The first item is gone, so start over from here
		start = end
		m.visualAnchor = m.element[end].Location
	}
	m.ResetSelected()
	for _, item := range m.element[min(start, end) : max(start, end)+1] {
		m.SetSelected(item.Location)
	}
}

func (m *Model) vimMove(key string, count int, target int) {
	step := m.vimStep(key)
	if step != 0 && count == 0 && m.visualAnchor == "" {
		// Wraps around at the ends, as without Vim motions
		m.moveCursorBy(step)
		return
	}
	m.scrollToCursor(m.clampToElements(target))
	if m.visualAnchor != "" {
		m.selectRangeTo(m.cursor)
	}
}

// vimMotion returns the index that a motion leads to, and whether key is a motion.
// Relative motions can lead out of range. count is 0 if none was typed.
func (m *Model) vimMotion(key string, count int) (int, bool) {
	times := max(1, count)
	page := m.getPageScrollSize()
	halfPage := max(1, page/2) //nolint:mnd // half
	top := m.renderIndex
	bottom := min(top+m.PanelElementHeight(), m.ElemCount()) - 1

	switch {
	case m.vimStep(key) != 0:
		return m.cursor + times*m.vimStep(key), true
	case key == "ctrl+d":
		return m.cursor + times*halfPage, true
	case key == "ctrl+u":
		return m.cursor - times*halfPage, true
	case key == "ctrl+f" || slices.Contains(common.Hotkeys.PageDown, key):
		return m.cursor + times*page, true
	case key == "ctrl+b" || slices.Contains(common.Hotkeys.PageUp, key):
		return m.cursor - times*page, true
	case key == "G" && count == 0:
		return m.ElemCount() - 1, true
	case key == "G" || key == "gg":
		return m.clampToElements(times - 1), true
	case key == "H":
		return min(top+times-1, bottom), true
	case key == "M":
		return (top + bottom) / 2, true //nolint:mnd // middle
	case key == "L":
		return max(bottom-times+1, top), true
	}
	return 0, false
}

// vimStep returns 1 if key moves down by one item, -1 if up, and 0 for any other key
func (m *Model) vimStep(key string) int {
	isSearching := m.SearchBar.Value() != ""
	isVisual := m.visualAnchor != ""
	switch {
	case slices.Contains(common.Hotkeys.ListDown, key),
		isSearching && key == "n",
		isVisual && slices.Contains(common.Hotkeys.FilePanelSelectModeItemsSelectDown, key):
		return 1
	case slices.Contains(common.Hotkeys.ListUp, key),
		isSearching && key == "N",
		isVisual && slices.Contains(common.Hotkeys.FilePanelSelectModeItemsSelectUp, key):
		return -1
	}
	return 0
}

func (m *Model) clampToElements(idx int) int {
	return max(0, min(idx, m.ElemCount()-1))
}

// isVimOperator tells whether key waits for a motion. Only single characters do,
// so that keys like delete or ctrl+c still act at once
func isVimOperator(key string) bool {
	return utf8.RuneCountInString(key) == 1 &&
		(slices.Contains(common.Hotkeys.DeleteItems, key) || slices.Contains(common.Hotkeys.CopyItems, key))
}

func actsOnItems(key string) bool {
	return slices.Contains(common.Hotkeys.DeleteItems, key) ||
		slices.Contains(common.Hotkeys.PermanentlyDeleteItems, key) ||
		slices.Contains(common.Hotkeys.CopyItems, key) ||
		slices.Contains(common.Hotkeys.CutItems, key)
}
