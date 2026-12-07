package filepanel

import "github.com/yorukot/superfile/src/internal/search"

// Clears results, cursor and any pending selection. Enter and Exit own Active and Root.
func (m *Model) ResetSearchState() {
	m.Search.Results = nil
	m.Search.MatchCount = 0
	m.Search.UnreadableDirs = 0
	m.Search.Done = false
	m.Search.Cursor = 0
	m.Search.RenderIndex = 0
	m.Search.restore = nil
}

// Clears results but remembers the selection for the next walk. A selection
// still waiting from an earlier rewalk wins over the current cursor.
func (m *Model) ResetSearchStateKeepingSelection() {
	restore := m.Search.restore
	if restore == nil {
		restore = &searchSelection{cursor: m.Search.Cursor}
		if result := m.GetSearchCursorResult(); result != nil {
			restore.path = result.Path
		}
	}
	m.ResetSearchState()
	m.Search.restore = restore
}

// Starts a session rooted at current location.
func (m *Model) EnterSearchMode() {
	m.Search.Active = true
	m.Search.Root = m.Location
	m.ResetSearchState()
	m.SearchBar.SetValue("")
	m.SearchBar.Focus()
}

// Leaves search mode and clears the session.
func (m *Model) ExitSearchMode() {
	m.Search.Active = false
	m.Search.Root = ""
	m.ResetSearchState()
	m.SearchBar.Blur()
	m.SearchBar.SetValue("")
}

// Merges a background progress snapshot into the session, keeping the cursor valid.
func (m *Model) ApplySearchProgress(p search.Progress) {
	m.Search.Results = p.Results
	m.Search.MatchCount = p.MatchCount
	m.Search.UnreadableDirs = p.UnreadableDirs
	m.Search.Done = p.Done
	if len(m.Search.Results) == 0 {
		m.Search.Cursor = 0
		m.Search.RenderIndex = 0
	} else {
		m.Search.Cursor = m.clampSearchCursor(m.Search.Cursor)
	}
	m.restoreSearchSelection()
}

// Reselects the pre-rewalk selection. Same path wins. Once done, it
// falls back to the old cursor index. While streaming it keeps waiting.
func (m *Model) restoreSearchSelection() {
	restore := m.Search.restore
	if restore == nil {
		return
	}
	if restore.path != "" {
		for i, r := range m.Search.Results {
			if r.Path == restore.path {
				m.searchScrollToCursor(i)
				m.Search.restore = nil
				return
			}
		}
	}
	if m.Search.Done {
		m.searchScrollToCursor(m.clampSearchCursor(restore.cursor))
		m.Search.restore = nil
	}
}

// Limits cursor to a valid result index. Results must not be empty.
func (m *Model) clampSearchCursor(cursor int) int {
	return min(max(cursor, 0), len(m.Search.Results)-1)
}

// Returns the result under the cursor, or nil when there are no results.
func (m *Model) GetSearchCursorResult() *search.Result {
	if len(m.Search.Results) == 0 {
		return nil
	}
	return &m.Search.Results[m.Search.Cursor]
}

// Moves the cursor and scrolls the view so the cursor stays visible.
func (m *Model) searchScrollToCursor(cursor int) {
	if cursor < 0 || cursor >= len(m.Search.Results) {
		return
	}
	m.Search.Cursor = cursor

	renderCount := m.PanelElementHeight()
	if m.Search.Cursor < m.Search.RenderIndex {
		m.Search.RenderIndex = m.Search.Cursor
	} else if m.Search.Cursor > m.Search.RenderIndex+renderCount-1 {
		m.Search.RenderIndex = m.Search.Cursor - renderCount + 1
	}
}

// Moves the cursor for a user key. The user's choice replaces any pending restore.
func (m *Model) searchUserMoveTo(cursor int) {
	m.Search.restore = nil
	m.searchScrollToCursor(cursor)
}

// Moves the cursor by delta, wrapping around the result list.
func (m *Model) searchMoveCursorBy(delta int) {
	if len(m.Search.Results) == 0 {
		return
	}
	cursor := (m.Search.Cursor + delta + len(m.Search.Results)) % len(m.Search.Results)
	m.searchUserMoveTo(cursor)
}

// Moves the search cursor up one result.
func (m *Model) SearchListUp() {
	m.searchMoveCursorBy(-1)
}

// Moves the search cursor down one result.
func (m *Model) SearchListDown() {
	m.searchMoveCursorBy(1)
}

// Moves the search cursor up one page.
func (m *Model) SearchPgUp() {
	m.searchPageScroll(-m.getPageScrollSize())
}

// Moves the search cursor down one page.
func (m *Model) SearchPgDown() {
	m.searchPageScroll(m.getPageScrollSize())
}

// Moves the cursor by delta without wrapping, clamped to the list.
func (m *Model) searchPageScroll(delta int) {
	if len(m.Search.Results) == 0 {
		return
	}
	m.searchUserMoveTo(m.clampSearchCursor(m.Search.Cursor + delta))
}
