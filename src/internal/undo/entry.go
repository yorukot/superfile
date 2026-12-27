package undo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/yorukot/superfile/src/internal/trash"
	"github.com/yorukot/superfile/src/pkg/utils"
)

const (
	PermanentlyDeleted = "Permanently deleted items cannot be restored."
	systemTrashOnly    = "superfile cannot restore items from this trash can. Your system can."

	maxProblemsShown = 3

	timestampStep = 2 * time.Second // of FAT, the coarsest one
)

// step moves one item back. It never overwrites and never deletes for good.
type step struct {
	from      string
	to        string // empty for the trash
	fromTrash bool
	info      os.FileInfo // the item when the step was added
	added     time.Time
}

// Entry reverses one file operation. Its steps run from last to first.
type Entry struct {
	steps   []step
	notes   []string // what cannot be reversed
	isRetry bool
}

// Created records a new item. It does nothing if path does not exist.
func (e *Entry) Created(path string) {
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		e.add(step{from: path})
	}
}

// Moved records an item that was moved or renamed.
func (e *Entry) Moved(from, to string) {
	e.add(step{from: to, to: from})
}

// Trashed records an item that was moved to the trash.
func (e *Entry) Trashed(result trash.Result) {
	if result.TrashedPath == "" {
		e.Note(systemTrashOnly)
		return
	}
	e.add(step{from: result.TrashedPath, to: result.OriginalPath, fromTrash: true})
}

// Note records something that cannot be reversed.
func (e *Entry) Note(note string) {
	if !slices.Contains(e.notes, note) {
		e.notes = append(e.notes, note)
	}
}

func (e *Entry) Len() int {
	return len(e.steps)
}

// Name is the item to show while the entry runs.
func (e *Entry) Name() string {
	if len(e.steps) == 0 {
		return ""
	}
	return e.steps[len(e.steps)-1].name()
}

func (e *Entry) add(s step) {
	info, err := os.Lstat(s.from)
	if err != nil {
		e.Note(fmt.Sprintf("%s cannot be restored: %v", s.name(), err))
		return
	}
	os.SameFile(info, info) // Windows reads the file ID only now
	s.info, s.added = info, time.Now()
	e.steps = append(e.steps, s)
}

func (e *Entry) isEmpty() bool {
	return len(e.steps) == 0 && len(e.notes) == 0
}

// Result tells what Run did.
type Result struct {
	Done     int
	problems []string
	reverse  Entry
	retry    Entry
}

// Run reverses what it can. A step that fails gets one more try, so that it cannot block older entries.
// That second try also moves items that were changed or replaced, because the user was told and asked again.
func (e *Entry) Run() Result {
	result := Result{retry: Entry{isRetry: true}}
	for _, s := range slices.Backward(e.steps) {
		if err := s.run(e.isRetry, &result.reverse); err != nil {
			result.problems = append(result.problems, s.describe(err))
			if !e.isRetry && !errors.Is(err, fs.ErrNotExist) {
				result.retry.steps = append(result.retry.steps, s)
			}
			continue
		}
		result.Done++
	}
	slices.Reverse(result.retry.steps)
	result.problems = append(result.problems, e.notes...)
	return result
}

// Message tells the user what did not work. It is empty if everything did.
func (r *Result) Message() string {
	shown := r.problems
	if len(shown) > maxProblemsShown {
		more := fmt.Sprintf("... and %d more", len(shown)-maxProblemsShown)
		shown = append(slices.Clone(shown[:maxProblemsShown]), more)
	}
	message := strings.Join(shown, "\n")
	if r.retry.Len() > 0 {
		message += "\n\nPress the same key to try once more, also with changed items."
	}
	return message
}

func (s *step) name() string {
	if s.fromTrash {
		return filepath.Base(s.to) // The trash may have given it another name
	}
	return filepath.Base(s.from)
}

func (s *step) describe(err error) string {
	switch {
	case s.fromTrash && errors.Is(err, fs.ErrNotExist):
		return s.name() + " is no longer in the trash can"
	case s.fromTrash:
		return fmt.Sprintf("%s stays in the trash can: %v", s.name(), err)
	default:
		return fmt.Sprintf("%s: %v", s.name(), err)
	}
}

func (s *step) run(force bool, reverse *Entry) error {
	if err := s.check(force); err != nil {
		return err
	}
	if s.to == "" {
		result, err := trash.Move(s.from)
		if err == nil {
			reverse.Trashed(result)
		}
		return err
	}

	if _, err := os.Stat(filepath.Dir(s.to)); err != nil {
		return fmt.Errorf("cannot open its folder %s", filepath.Dir(s.to))
	}
	move := utils.MoveNoReplace
	if s.fromTrash {
		move = trash.Restore
	}
	err := move(s.from, s.to)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("the name %s is taken", filepath.Base(s.to))
	}
	if err != nil {
		return err
	}
	if s.fromTrash {
		reverse.Created(s.to)
	} else {
		reverse.Moved(s.from, s.to)
	}
	return nil
}

// check makes sure that the item is still the one the operation left there.
func (s *step) check(force bool) error {
	info, err := os.Lstat(s.from)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w any more", fs.ErrNotExist)
	}
	if err != nil {
		return err
	}
	replaced := !os.SameFile(s.info, info) || s.info.Mode().Type() != info.Mode().Type()
	switch {
	case replaced && s.fromTrash:
		return errors.New("the trash can has another item in its place")
	case force:
		return nil
	case replaced:
		return errors.New("it was replaced since")
	case s.to == "" && s.changed(info):
		return errors.New("it was changed since")
	}
	return nil
}

// changed also looks into folders. That can take a while, so it runs on undo and not after every operation.
func (s *step) changed(info os.FileInfo) bool {
	sameTime := info.ModTime().Equal(s.info.ModTime())
	if !info.IsDir() {
		return !sameTime || info.Size() != s.info.Size()
	}
	if !sameTime {
		// An empty folder holds nothing to lose. It has a new time after an undone paste into it.
		entries, err := os.ReadDir(s.from)
		return err != nil || len(entries) > 0
	}
	newer := false
	err := filepath.WalkDir(s.from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == s.from {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(s.added.Add(timestampStep)) {
			newer = true
			return fs.SkipAll
		}
		return nil
	})
	return newer || err != nil
}
