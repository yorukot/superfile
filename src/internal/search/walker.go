package search

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type walkDir struct {
	abs  string
	rel  string
	real string
}

type walker struct {
	rootReal      string
	includeHidden bool
	unreadable    *int
	visit         func(relPath string, isDir bool)
	pending       []walkDir
	// Real paths of directories walked outside the root.
	followed map[string]struct{}
}

// walk visits entries under root relative to root. It follows a symlinked dir
// only when the target is outside root and not walked yet. It counts and skips
// unreadable dirs. It stops when ctx cancels.
func walk(ctx context.Context, root string, includeHidden bool, unreadable *int,
	visit func(relPath string, isDir bool)) {
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		*unreadable++
		return
	}
	w := walker{
		rootReal:      rootReal,
		includeHidden: includeHidden,
		unreadable:    unreadable,
		visit:         visit,
		pending:       []walkDir{{abs: root, real: rootReal}},
		followed:      map[string]struct{}{},
	}
	for len(w.pending) > 0 {
		if ctx.Err() != nil {
			return
		}
		dir := w.pending[len(w.pending)-1]
		w.pending = w.pending[:len(w.pending)-1]
		w.readDir(ctx, dir)
	}
}

// Visits the entries of dir and queues its subdirectories in name order.
func (w *walker) readDir(ctx context.Context, dir walkDir) {
	entries, err := os.ReadDir(dir.abs)
	if err != nil {
		*w.unreadable++
		return
	}
	var subdirs []walkDir
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		name := entry.Name()
		if !w.includeHidden && strings.HasPrefix(name, ".") {
			continue
		}
		child := walkDir{
			abs:  filepath.Join(dir.abs, name),
			rel:  filepath.Join(dir.rel, name),
			real: filepath.Join(dir.real, name),
		}
		switch {
		case entry.IsDir():
			w.visit(child.rel, true)
			if w.enter(child.real) {
				subdirs = append(subdirs, child)
			}
		case entry.Type()&fs.ModeSymlink != 0:
			if target, ok := w.followSymlink(child); ok {
				subdirs = append(subdirs, target)
			}
		default:
			w.visit(child.rel, false)
		}
	}
	for i := len(subdirs) - 1; i >= 0; i-- {
		w.pending = append(w.pending, subdirs[i])
	}
}

// Visits a symlink and reports the directory to walk through it, if any.
// Broken links and links to files report as files.
func (w *walker) followSymlink(link walkDir) (walkDir, bool) {
	info, err := os.Stat(link.abs)
	if err != nil || !info.IsDir() {
		w.visit(link.rel, false)
		return walkDir{}, false
	}
	w.visit(link.rel, true)
	real, err := filepath.EvalSymlinks(link.abs)
	if err != nil {
		*w.unreadable++
		return walkDir{}, false
	}
	if isWithin(real, w.rootReal) || isWithin(w.rootReal, real) {
		return walkDir{}, false
	}
	if !w.enter(real) {
		return walkDir{}, false
	}
	link.real = real
	return link, true
}

// Reports whether the walk should read the directory at real. A directory
// outside the root is read once, however many links reach it.
func (w *walker) enter(real string) bool {
	if isWithin(real, w.rootReal) {
		return true
	}
	if _, seen := w.followed[real]; seen {
		return false
	}
	w.followed[real] = struct{}{}
	return true
}

// Reports whether path is dir or inside it.
func isWithin(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
