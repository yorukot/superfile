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
	followed      map[string]struct{}
}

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

func (w *walker) followSymlink(link walkDir) (walkDir, bool) {
	info, err := os.Stat(link.abs)
	if err != nil || !info.IsDir() {
		w.visit(link.rel, false)
		return walkDir{}, false
	}
	w.visit(link.rel, true)
	targetReal, err := filepath.EvalSymlinks(link.abs)
	if err != nil {
		*w.unreadable++
		return walkDir{}, false
	}
	if isWithin(targetReal, w.rootReal) || isWithin(w.rootReal, targetReal) {
		return walkDir{}, false
	}
	if !w.enter(targetReal) {
		return walkDir{}, false
	}
	link.real = targetReal
	return link, true
}

func (w *walker) enter(dirReal string) bool {
	if isWithin(dirReal, w.rootReal) {
		return true
	}
	if _, seen := w.followed[dirReal]; seen {
		return false
	}
	w.followed[dirReal] = struct{}{}
	return true
}

func isWithin(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
