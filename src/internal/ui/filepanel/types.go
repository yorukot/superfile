package filepanel

import (
	"context"
	"os"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"

	"github.com/yorukot/superfile/src/internal/ui/sortmodel"
)

// Make sure to use New() to ensure that maps are initialized
// zero value `Model{}`, or direct initialization should be avoided
// or used very carefully if needed
type Model struct {

	// Note: We have tried to minimize direct access to cursor,
	// and read it via GetCursor() at most places, to make it easier
	// to find and harder to cause bugs of invalid value getting set to cursor
	cursor      int
	renderIndex int
	IsFocused   bool
	Location    string
	// Dimension fields
	width  int // Total width including borders
	height int // Total height including borders

	SortKind     sortmodel.SortKind
	SortReversed bool

	PanelMode PanelMode
	// key is file location, value order of selection
	selected           map[string]int
	selectOrderCounter int
	element            []Element
	DirectoryRecords   map[string]directoryRecord
	Rename             textinput.Model
	Renaming           bool
	SearchBar          textinput.Model
	LastTimeGetElement time.Time
	TargetFile         string             // filename to position cursor on after load
	columns            []columnDefinition // columns for rendering
	// key is directory location
	dirSizes map[string]dirSizeEntry

	// State of the Vim motions, see vim.go
	vimCmd vimCommand
	// Location where a Vim range selection starts, empty if there is none
	visualAnchor string
	// The range was selected by an operator like 3dd, not by v
	rangeByOperator bool
	// The range was started by v, but doesn't follow the cursor anymore
	rangeFrozen bool
}

// State of a directory size calculation started by the user
type dirSizeEntry struct {
	calculating bool
	reqID       int
	cancel      context.CancelFunc
	// The result is not shown anymore if the directory's modification time
	// changes from modTime to a time after startTime.
	// Note: Only checking for a change is not enough, as on Windows, the modification
	// time of a directory in its parent's listing can be updated late, to an earlier time.
	// Only checking startTime is not enough either, as the directory may have a
	// modification time in the future.
	modTime   time.Time
	startTime time.Time
	size      int64
	partial   bool
}

// DirSizeResult is the outcome of a directory size calculation
type DirSizeResult struct {
	Location string
	ReqID    int
	Size     int64
	// Some entries inside the directory could not be read
	Partial bool
	Err     error
}

// Record for directory navigation
type directoryRecord struct {
	directoryCursor int
	directoryRender int
}

// Element within a file panel
type Element struct {
	Name          string
	Location      string
	Directory     bool
	Info          os.FileInfo
	ChildCount    int
	ChildCountErr error
}

// Type representing the mode of the panel
type PanelMode uint

// Constants for select mode or browser mode
const (
	SelectMode PanelMode = iota
	BrowserMode
)

type sliceOrderFunc func(i, j int) bool

type columnRenderer func(indexElement int, columnWidth int) string

type columnDefinition struct {
	Name         string
	Size         int
	HeaderAlign  lipgloss.Position
	columnRender columnRenderer
}
