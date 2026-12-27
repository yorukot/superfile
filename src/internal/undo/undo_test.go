package undo

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/internal/trash"
	"github.com/yorukot/superfile/src/pkg/utils"
)

func write(t *testing.T, path, content string) string {
	t.Helper()
	utils.SetupFilesWithData(t, []byte(content), path)
	return path
}

func requireContent(t *testing.T, path, content string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, content, string(data))
}

// replace puts another file at path. Removing first could reuse the inode.
func replace(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.Rename(write(t, path+".new", content), path))
}

// needsRestorableTrash also returns a name that no other test run uses in the real Trash of macOS.
func needsRestorableTrash(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if err := trash.Init(); err != nil || runtime.GOOS == utils.OsWindows {
		t.Skipf("no trash that tells where its items are: %v", err)
	}
	return fmt.Sprintf("spf-undo-%d", time.Now().UnixNano())
}

func moved(t *testing.T, from, to string) Entry {
	t.Helper()
	require.NoError(t, os.Rename(from, to))
	var entry Entry
	entry.Moved(from, to)
	return entry
}

func TestMovedUndoAndRedo(t *testing.T) {
	dir := t.TempDir()
	a, b := write(t, filepath.Join(dir, "a"), "1"), filepath.Join(dir, "b")
	entry := moved(t, a, b)
	write(t, b, "edited in place")

	undone := entry.Run()
	assert.Empty(t, undone.Message())
	requireContent(t, a, "edited in place")
	assert.NoFileExists(t, b)

	redone := undone.reverse.Run()
	assert.Empty(t, redone.Message())
	requireContent(t, b, "edited in place")
	assert.Equal(t, 1, redone.reverse.Len())
}

func TestMovedSymlink(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := os.Symlink("missing", a); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	entry := moved(t, a, b)
	result := entry.Run()
	assert.Empty(t, result.Message())
	target, err := os.Readlink(a)
	require.NoError(t, err)
	assert.Equal(t, "missing", target)
}

func TestReplacedItemMovesOnlyAfterAsking(t *testing.T) {
	dir := t.TempDir()
	a, b := write(t, filepath.Join(dir, "a"), "1"), filepath.Join(dir, "b")
	entry := moved(t, a, b)
	replace(t, b, "another file, or saved by an editor that replaces files")

	first := entry.Run()
	assert.Contains(t, first.Message(), "b: it was replaced since")
	assert.NoFileExists(t, a)
	assert.Zero(t, first.reverse.Len())

	second := first.retry.Run()
	assert.Empty(t, second.Message())
	assert.FileExists(t, a)
}

func TestTakenNameIsNeverOverwritten(t *testing.T) {
	dir := t.TempDir()
	a, b := write(t, filepath.Join(dir, "a"), "1"), filepath.Join(dir, "b")
	entry := moved(t, a, b)
	write(t, a, "newer")

	first := entry.Run()
	assert.Contains(t, first.Message(), "b: the name a is taken")
	second := first.retry.Run()
	assert.Contains(t, second.Message(), "b: the name a is taken")
	assert.True(t, second.retry.isEmpty(), "must not block older entries")
	requireContent(t, a, "newer")
	requireContent(t, b, "1")

	require.NoError(t, os.Remove(a))
	assert.Equal(t, 1, first.retry.Run().Done, "works once the name is free")
	requireContent(t, a, "1")
}

func TestPartialRun(t *testing.T) {
	dir := t.TempDir()
	var entry Entry
	for _, name := range []string{"1", "2", "3"} {
		from, to := write(t, filepath.Join(dir, name), name), filepath.Join(dir, "new"+name)
		require.NoError(t, os.Rename(from, to))
		entry.Moved(from, to)
	}
	require.NoError(t, os.Remove(filepath.Join(dir, "new2")))
	entry.Note("a note")

	result := entry.Run()
	assert.Equal(t, 2, result.Done)
	assert.Contains(t, result.Message(), "new2: file does not exist any more\na note")
	assert.True(t, result.retry.isEmpty(), "a missing item needs no second try")
	requireContent(t, filepath.Join(dir, "1"), "1")
	requireContent(t, filepath.Join(dir, "3"), "3")
	assert.Equal(t, 2, result.reverse.Run().Done)
	assert.FileExists(t, filepath.Join(dir, "new1"))
	assert.FileExists(t, filepath.Join(dir, "new3"))
}

func TestTrashedItemWasReplaced(t *testing.T) {
	dir := t.TempDir()
	original, trashed := filepath.Join(dir, "a"), write(t, filepath.Join(dir, "trashed"), "1")
	var entry Entry
	entry.Trashed(trash.Result{OriginalPath: original, TrashedPath: trashed})
	replace(t, trashed, "something else")

	first := entry.Run()
	assert.Contains(t, first.Message(), "a stays in the trash can")
	second := first.retry.Run()
	assert.Contains(t, second.Message(), "another item")
	assert.NoFileExists(t, original)
	requireContent(t, trashed, "something else")
}

func TestTrashedWithoutPath(t *testing.T) {
	var entry Entry
	entry.Trashed(trash.Result{OriginalPath: "a"})
	entry.Trashed(trash.Result{OriginalPath: "b"})
	assert.Zero(t, entry.Len())
	result := entry.Run()
	assert.Equal(t, systemTrashOnly, result.Message())
	assert.True(t, result.reverse.isEmpty())
}

func TestCreatedUndoAndRedo(t *testing.T) {
	name := needsRestorableTrash(t)
	path := write(t, filepath.Join(t.TempDir(), name), "1")
	var entry Entry
	entry.Created(path)
	entry.Created(path + "-missing")
	require.Equal(t, 1, entry.Len())

	undone := entry.Run()
	assert.Empty(t, undone.Message())
	assert.NoFileExists(t, path)
	trashed := undone.reverse.steps[0].from
	requireContent(t, trashed, "1")

	redone := undone.reverse.Run()
	assert.Empty(t, redone.Message())
	requireContent(t, path, "1")
	assert.NoFileExists(t, trashed)
	assert.Equal(t, 1, redone.reverse.Len())
}

func TestCreatedButEdited(t *testing.T) {
	path := write(t, filepath.Join(t.TempDir(), "a"), "")
	var entry Entry
	entry.Created(path)
	write(t, path, "work")

	result := entry.Run()
	assert.Contains(t, result.Message(), "a: it was changed since")
	requireContent(t, path, "work")
}

func TestCreatedFolderWithNewerFile(t *testing.T) {
	name := needsRestorableTrash(t)
	folder := filepath.Join(t.TempDir(), name)
	deep := filepath.Join(folder, "sub", "file")
	utils.SetupDirectories(t, filepath.Dir(deep))
	write(t, deep, "1")
	var entry Entry
	entry.Created(folder)
	later := time.Now().Add(time.Minute)
	require.NoError(t, os.Chtimes(deep, later, later))

	first := entry.Run()
	assert.Contains(t, first.Message(), "it was changed since")
	assert.FileExists(t, deep)

	second := first.retry.Run()
	assert.Empty(t, second.Message())
	assert.NoDirExists(t, folder)
	assert.FileExists(t, filepath.Join(second.reverse.steps[0].from, "sub", "file"))
}

func TestHistory(t *testing.T) {
	note := func(text string) Entry { return Entry{notes: []string{text}} }
	record := func(h *History, text string) {
		h.Begin()
		h.End(note(text))
	}
	notes := func(entries []Entry) []string {
		result := []string{}
		for _, entry := range entries {
			result = append(result, entry.notes...)
		}
		return result
	}

	t.Run("Refused while an operation runs", func(t *testing.T) {
		var h History
		record(&h, "a")
		h.Begin()
		_, err := h.Take(false)
		require.ErrorContains(t, err, "still running")
		h.End(Entry{})
		entry, err := h.Take(false)
		require.NoError(t, err)
		assert.Equal(t, note("a"), entry)
		_, err = h.Take(false)
		require.ErrorContains(t, err, "still running", "undo itself counts")
	})

	t.Run("A new operation ends redo", func(t *testing.T) {
		var h History
		record(&h, "a")
		_, err := h.Take(false)
		require.NoError(t, err)
		h.Finish(false, Result{reverse: note("a")})
		h.Begin()
		h.End(Entry{})
		assert.Equal(t, []string{"a"}, notes(h.redo), "it changed nothing")
		record(&h, "b")
		_, err = h.Take(true)
		require.ErrorContains(t, err, "nothing left")
	})

	t.Run("Operation finishes during undo", func(t *testing.T) {
		var h History
		record(&h, "a")
		record(&h, "b")
		_, err := h.Take(false)
		require.NoError(t, err)
		record(&h, "c")
		h.Finish(false, Result{reverse: note("b"), retry: note("rest of b")})
		assert.Equal(t, []string{"a", "rest of b", "c"}, notes(h.undo))
		assert.Empty(t, h.redo)
	})

	t.Run("Operation finishes during redo", func(t *testing.T) {
		var h History
		record(&h, "a")
		h.redo = []Entry{note("b")}
		_, err := h.Take(true)
		require.NoError(t, err)
		record(&h, "c")
		h.Finish(true, Result{reverse: note("b"), retry: note("rest of b")})
		assert.Equal(t, []string{"a", "b", "c"}, notes(h.undo))
		assert.Empty(t, h.redo)
	})
}
