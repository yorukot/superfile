package internal

import (
	"log/slog"

	"github.com/yorukot/superfile/src/internal/common"
)

func wheelMainAction(msg string, m *model) {
	slog.Debug("wheelMainAction called", "msg", msg, "focusPanel", m.focusPanel)

	// The wheel moves the cursor of the focused panel. When that panel already shows
	// everything it holds, moving the cursor reveals nothing, so the wheel is a no-op
	// instead of walking the cursor round the list (#1752).
	if !focusedPanelCanScroll(m) {
		slog.Debug("Ignoring wheel event: focused panel has nothing to scroll")
		return
	}

	var action func()
	switch msg {
	case "wheelup":
		switch m.focusPanel {
		case sidebarFocus:
			action = func() { m.sidebarModel.ListUp() }
		case processBarFocus:
			action = func() { m.processBarModel.ListUp() }
		case metadataFocus:
			action = func() { m.fileMetaData.ListUp() }
		case nonePanelFocus:
			action = func() { m.getFocusedFilePanel().ListUp() }
		}

	case "wheeldown":
		switch m.focusPanel {
		case sidebarFocus:
			action = func() { m.sidebarModel.ListDown() }
		case processBarFocus:
			action = func() { m.processBarModel.ListDown() }
		case metadataFocus:
			action = func() { m.fileMetaData.ListDown() }
		case nonePanelFocus:
			action = func() { m.getFocusedFilePanel().ListDown() }
		}
	default:
		slog.Error("Unexpected type of mouse action in wheelMainAction", "msg", msg)
		return
	}

	for range common.WheelRunTime {
		action()
	}
}

// focusedPanelCanScroll reports whether the focused panel holds more rows than it renders
// at once. Panels the wheel does not handle report false, keeping the wheel a no-op there.
func focusedPanelCanScroll(m *model) bool {
	switch m.focusPanel {
	case sidebarFocus:
		return m.sidebarModel.CanScroll()
	case processBarFocus:
		return m.processBarModel.CanScroll()
	case metadataFocus:
		return m.fileMetaData.CanScroll()
	case nonePanelFocus:
		return m.getFocusedFilePanel().CanScroll()
	default:
		return false
	}
}
