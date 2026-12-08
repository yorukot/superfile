package internal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/pkg/utils"
)

func TestMoveElementDoesNotOverwriteExisting(t *testing.T) {
	t.Run("File with same name", func(t *testing.T) {
		dir := t.TempDir()
		srcDir := filepath.Join(dir, "a")
		dstDir := filepath.Join(dir, "b")
		utils.SetupDirectories(t, srcDir, dstDir)
		src := filepath.Join(srcDir, "test.txt")
		dst := filepath.Join(dstDir, "test.txt")
		utils.SetupFilesWithData(t, []byte("A"), src)
		utils.SetupFilesWithData(t, []byte("B"), dst)

		require.NoError(t, moveElement(src, dst))

		assert.NoFileExists(t, src, "source should be moved away")
		assertFileContent(t, dst, "B")
		assertFileContent(t, filepath.Join(dstDir, "test(1).txt"), "A")
	})

	t.Run("Directory with same name", func(t *testing.T) {
		dir := t.TempDir()
		srcDir := filepath.Join(dir, "a", "data")
		dstDir := filepath.Join(dir, "b", "data")
		utils.SetupDirectories(t, srcDir, dstDir)
		utils.SetupFilesWithData(t, []byte("A"), filepath.Join(srcDir, "test.txt"))
		utils.SetupFilesWithData(t, []byte("B"), filepath.Join(dstDir, "test.txt"))

		require.NoError(t, moveElement(srcDir, dstDir))

		assert.NoDirExists(t, srcDir, "source should be moved away")
		assertFileContent(t, filepath.Join(dstDir, "test.txt"), "B")
		assertFileContent(t, filepath.Join(dir, "b", "data(1)", "test.txt"), "A")
	})

	t.Run("Empty directory with same name", func(t *testing.T) {
		dir := t.TempDir()
		srcDir := filepath.Join(dir, "a", "data")
		dstDir := filepath.Join(dir, "b", "data")
		utils.SetupDirectories(t, srcDir, dstDir)
		utils.SetupFilesWithData(t, []byte("A"), filepath.Join(srcDir, "test.txt"))

		require.NoError(t, moveElement(srcDir, dstDir))

		assert.NoDirExists(t, srcDir, "source should be moved away")
		assert.DirExists(t, dstDir, "existing empty directory should stay")
		assertFileContent(t, filepath.Join(dir, "b", "data(1)", "test.txt"), "A")
	})

	t.Run("Dangling symlinks with same name", func(t *testing.T) {
		dir := t.TempDir()
		srcDir := filepath.Join(dir, "a")
		dstDir := filepath.Join(dir, "b")
		utils.SetupDirectories(t, srcDir, dstDir)
		src := filepath.Join(srcDir, "test.txt")
		utils.SetupFilesWithData(t, []byte("A"), src)
		missing := filepath.Join(dir, "missing")
		dst := filepath.Join(dstDir, "test.txt")
		dst1 := filepath.Join(dstDir, "test(1).txt")
		// Both the destination and the first candidate name are dangling symlinks
		for _, link := range []string{dst, dst1} {
			if err := os.Symlink(missing, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		}

		require.NoError(t, moveElement(src, dst))

		assert.NoFileExists(t, src, "source should be moved away")
		for _, link := range []string{dst, dst1} {
			target, err := os.Readlink(link)
			require.NoError(t, err, "existing symlink should stay")
			assert.Equal(t, missing, target)
		}
		assertFileContent(t, filepath.Join(dstDir, "test(2).txt"), "A")
	})

	t.Run("No existing destination", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "a", "test.txt")
		dst := filepath.Join(dir, "b", "test.txt")
		utils.SetupDirectories(t, filepath.Dir(src), filepath.Dir(dst))
		utils.SetupFilesWithData(t, []byte("A"), src)

		require.NoError(t, moveElement(src, dst))

		assert.NoFileExists(t, src, "source should be moved away")
		assertFileContent(t, dst, "A")
	})
}

func assertFileContent(t *testing.T, path string, expected string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, expected, string(data))
}
