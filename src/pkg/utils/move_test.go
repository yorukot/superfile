package utils

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMoveNoReplaceKeepsExisting(t *testing.T) {
	// moveByCopy is what runs between two filesystems
	for name, move := range map[string]func(string, string) error{
		"rename": MoveNoReplace, "check first": renameIfFree, "copy": moveByCopy,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src, file := filepath.Join(dir, "src"), filepath.Join(dir, "file")
			emptyDir, link := filepath.Join(dir, "dir"), filepath.Join(dir, "link")
			SetupFilesWithData(t, []byte("new"), src)
			SetupFilesWithData(t, []byte("old"), file)
			SetupDirectories(t, emptyDir)
			taken := []string{file, emptyDir}
			if os.Symlink("missing", link) == nil {
				taken = append(taken, link)
			}

			for _, dst := range taken {
				require.ErrorIs(t, move(src, dst), fs.ErrExist, dst)
			}
			requireContent(t, src, "new")
			requireContent(t, file, "old")
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Len(t, entries, len(taken)+1, "no copy is left behind")
		})
	}
}

func TestMoveNoReplaceOnlyCaseDiffers(t *testing.T) {
	dir := t.TempDir()
	SetupFilesWithData(t, []byte("a"), filepath.Join(dir, "name.txt"))
	require.NoError(t, MoveNoReplace(filepath.Join(dir, "name.txt"), filepath.Join(dir, "NAME.txt")))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "NAME.txt", entries[0].Name())
}

func TestMoveByCopyKeepsTree(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	SetupDirectories(t, filepath.Join(src, "sub"))
	SetupFilesWithData(t, []byte("a"), filepath.Join(src, "sub", "file"))
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	require.NoError(t, os.Chtimes(filepath.Join(src, "sub", "file"), old, old))
	links := map[string]string{"to-dir": "sub", "to-file": filepath.Join("sub", "file"), "dangling": "missing"}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(src, name)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}

	require.NoError(t, moveByCopy(src, dst))
	assert.NoDirExists(t, src)
	requireContent(t, filepath.Join(dst, "sub", "file"), "a")
	info, err := os.Stat(filepath.Join(dst, "sub", "file"))
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(old))
	for name, want := range links {
		target, err := os.Readlink(filepath.Join(dst, name))
		require.NoError(t, err)
		assert.Equal(t, want, target)
	}
}

func TestMoveByCopyFailure(t *testing.T) {
	if runtime.GOOS == OsWindows || os.Getuid() == 0 {
		t.Skip("needs permission bits that apply to this user")
	}
	setup := func(t *testing.T) (string, string, string) {
		t.Helper()
		dir := t.TempDir()
		src := filepath.Join(dir, "a", "src")
		SetupDirectories(t, src, filepath.Join(dir, "b"))
		SetupFilesWithData(t, []byte("1"), filepath.Join(src, "1"))
		SetupFilesWithData(t, []byte("2"), filepath.Join(src, "2"))
		return dir, src, filepath.Join(dir, "b", "dst")
	}

	t.Run("Copy fails, nothing is left and a retry works", func(t *testing.T) {
		dir, src, dst := setup(t)
		require.NoError(t, os.Chmod(filepath.Join(src, "2"), 0))
		require.ErrorIs(t, moveByCopy(src, dst), fs.ErrPermission)
		requireContent(t, filepath.Join(src, "1"), "1")
		entries, err := os.ReadDir(filepath.Join(dir, "b"))
		require.NoError(t, err)
		assert.Empty(t, entries)

		require.NoError(t, os.Chmod(filepath.Join(src, "2"), 0o600))
		require.NoError(t, moveByCopy(src, dst))
		requireContent(t, filepath.Join(dst, "2"), "2")
	})

	t.Run("Copy fails and cannot be cleaned up, the error names it", func(t *testing.T) {
		dir, src, dst := setup(t)
		readOnly := filepath.Join(src, "0")
		SetupDirectories(t, readOnly)
		SetupFiles(t, filepath.Join(readOnly, "file"))
		require.NoError(t, os.Chmod(readOnly, 0o500))
		require.NoError(t, os.Chmod(filepath.Join(src, "2"), 0))
		err := moveByCopy(src, dst)
		leftovers, globErr := filepath.Glob(filepath.Join(dir, "b", ".superfile-*"))
		require.NoError(t, globErr)
		t.Cleanup(func() {
			for _, path := range append(leftovers, src) {
				_ = os.Chmod(filepath.Join(path, "0"), 0o700)
			}
		})
		require.ErrorIs(t, err, fs.ErrPermission)
		require.Len(t, leftovers, 1)
		require.ErrorContains(t, err, leftovers[0])
		assert.NoDirExists(t, dst)
		assert.FileExists(t, filepath.Join(readOnly, "file"))
	})

	t.Run("Original cannot be removed, the copy stays", func(t *testing.T) {
		_, src, dst := setup(t)
		require.NoError(t, os.Chmod(filepath.Dir(src), 0o500))
		t.Cleanup(func() { _ = os.Chmod(filepath.Dir(src), 0o700) })
		require.ErrorContains(t, moveByCopy(src, dst), "failed to remove the original")
		requireContent(t, filepath.Join(dst, "1"), "1")
		requireContent(t, filepath.Join(dst, "2"), "2")
	})
}

func TestMoveNoReplaceBetweenFilesystems(t *testing.T) {
	src, err := os.MkdirTemp("/dev/shm", "superfile-") //nolint:usetesting // Must not be on the filesystem of t.TempDir
	if err != nil {
		t.Skipf("no other filesystem: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(src) })
	SetupFilesWithData(t, []byte("a"), filepath.Join(src, "file"))
	dst := filepath.Join(t.TempDir(), "dst")

	require.NoError(t, MoveNoReplace(src, dst))
	assert.NoDirExists(t, src)
	requireContent(t, filepath.Join(dst, "file"), "a")
}

func requireContent(t *testing.T, path, content string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, content, string(data))
}
