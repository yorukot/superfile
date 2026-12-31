// Package undo reverses the file operations of this session.
package undo

import (
	"errors"
	"slices"
)

// History must only be used from the update loop.
type History struct {
	undo    []Entry
	redo    []Entry
	running int // file operations, and undo or redo itself
	taken   int // length of undo when the last entry was taken
}

// Begin must be called when a file operation starts. End must follow.
func (h *History) Begin() {
	h.running++
}

func (h *History) End(entry Entry) {
	h.running--
	if entry.isEmpty() {
		return
	}
	h.undo = append(h.undo, entry)
	h.redo = nil
}

// Take removes the newest entry. After it ran, Finish must follow.
func (h *History) Take(redo bool) (Entry, error) {
	if h.running > 0 {
		return Entry{}, errors.New("a file operation is still running")
	}
	stack := &h.undo
	if redo {
		stack = &h.redo
	}
	if len(*stack) == 0 {
		return Entry{}, errors.New("there is nothing left")
	}
	last := len(*stack) - 1
	entry := (*stack)[last]
	*stack = (*stack)[:last]
	h.running++
	h.taken = len(h.undo)
	return entry, nil
}

func (h *History) Finish(redo bool, result Result) {
	h.running--
	toUndo, toRedo := result.retry, result.reverse
	if redo {
		toUndo, toRedo = toRedo, toUndo
	}
	// Another operation may have finished meanwhile. It is newer than what goes back on
	// the undo stack, and nothing can be redone after it.
	if len(h.undo) == h.taken && !toRedo.isEmpty() {
		h.redo = append(h.redo, toRedo)
	}
	if !toUndo.isEmpty() {
		h.undo = slices.Insert(h.undo, h.taken, toUndo)
	}
}
