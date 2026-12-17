package internal

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"filippo.io/age"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testPassword = "correct horse battery staple"

func TestEncryptDecryptFileRoundTrip(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "secret.txt")
	content := []byte("top secret content with spaces\n")
	require.NoError(t, os.WriteFile(src, content, 0o644))

	require.NoError(t, encryptFileWithPassword(src, testPassword, extractionProcessBar(t)))

	encrypted := src + ".age"
	info, err := os.Stat(encrypted)
	require.NoError(t, err)
	if runtime.GOOS != "windows" { // Windows has no Unix permission bits
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
	ciphertext, err := os.ReadFile(encrypted)
	require.NoError(t, err)
	assert.NotContains(t, string(ciphertext), "top secret")

	require.NoError(t, os.Remove(src))
	require.NoError(t, decryptFileWithPassword(encrypted, testPassword, extractionProcessBar(t)))

	got, err := os.ReadFile(src)
	require.NoError(t, err)
	assert.Equal(t, content, got)
}

func TestEncryptFileLargerThanAgeChunk(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "big.bin")
	// age encrypts in 64 KiB chunks; use several chunks plus a remainder.
	content := make([]byte, 5*64*1024+123)
	_, err := rand.Read(content)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(src, content, 0o644))

	require.NoError(t, encryptFileWithPassword(src, testPassword, extractionProcessBar(t)))
	require.NoError(t, os.Remove(src))
	require.NoError(t, decryptFileWithPassword(src+".age", testPassword, extractionProcessBar(t)))

	got, err := os.ReadFile(src)
	require.NoError(t, err)
	assert.Equal(t, content, got)
}

func TestDecryptFileUppercaseExtension(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "notes.txt")
	require.NoError(t, os.WriteFile(src, []byte("hello"), 0o644))
	require.NoError(t, encryptFileWithPassword(src, testPassword, extractionProcessBar(t)))
	require.NoError(t, os.Remove(src))

	upper := filepath.Join(root, "notes.txt.AGE")
	require.NoError(t, os.Rename(src+".age", upper))
	require.NoError(t, decryptFileWithPassword(upper, testPassword, extractionProcessBar(t)))

	got, err := os.ReadFile(src)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(got))
}

func TestDecryptFileWrongPasswordLeavesNoOutput(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "data.txt")
	require.NoError(t, os.WriteFile(src, []byte("payload"), 0o644))
	require.NoError(t, encryptFileWithPassword(src, testPassword, extractionProcessBar(t)))
	require.NoError(t, os.Remove(src))

	err := decryptFileWithPassword(src+".age", "wrong password", extractionProcessBar(t))
	require.Error(t, err)
	assert.NoFileExists(t, src)
}

func TestDecryptFileCorruptedLeavesNoPartialOutput(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "big.bin")
	content := make([]byte, 3*64*1024)
	_, err := rand.Read(content)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(src, content, 0o644))
	require.NoError(t, encryptFileWithPassword(src, testPassword, extractionProcessBar(t)))
	require.NoError(t, os.Remove(src))

	// Corrupt the last chunk so the header and first chunks still decrypt.
	encrypted := src + ".age"
	data, err := os.ReadFile(encrypted)
	require.NoError(t, err)
	data[len(data)-10] ^= 0xFF
	require.NoError(t, os.WriteFile(encrypted, data, 0o600))

	err = decryptFileWithPassword(encrypted, testPassword, extractionProcessBar(t))
	require.Error(t, err)
	assert.NoFileExists(t, src)
}

func writeTestTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
}

func assertTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		require.NoError(t, err, name)
		assert.Equal(t, want, string(got), name)
	}
}

func TestEncryptDecryptFolderRoundTrip(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "project")
	files := map[string]string{
		"readme.md":       "# readme",
		"nested/a.txt":    "a",
		"nested/deep/b":   "b",
		"with space.txt":  "spaces ok",
		"nested/中文.txt":   "unicode",
		"nested/empty.go": "",
	}
	writeTestTree(t, src, files)
	require.NoError(t, os.MkdirAll(filepath.Join(src, "emptydir"), 0o755))

	require.NoError(t, encryptFolderWithPassword(src, testPassword, extractionProcessBar(t)))
	require.FileExists(t, src+".tar.age")

	require.NoError(t, os.RemoveAll(src))
	require.NoError(t, decryptAndExtractTarWithPassword(src+".tar.age", testPassword, extractionProcessBar(t)))

	assertTree(t, src, files)
	assert.DirExists(t, filepath.Join(src, "emptydir"))

	// The archive's root folder maps to the output folder itself and must not
	// be created again inside it.
	entries, err := os.ReadDir(src)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.ElementsMatch(t, []string{"readme.md", "nested", "with space.txt", "emptydir"}, names)
}

func TestDecryptFolderDoesNotOverwriteExistingFolder(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "project")
	writeTestTree(t, src, map[string]string{"file.txt": "original"})
	require.NoError(t, encryptFolderWithPassword(src, testPassword, extractionProcessBar(t)))

	// The user edits the original folder after encrypting it.
	writeTestTree(t, src, map[string]string{"file.txt": "edited after encryption"})

	require.NoError(t, decryptAndExtractTarWithPassword(src+".tar.age", testPassword, extractionProcessBar(t)))

	assertTree(t, src, map[string]string{"file.txt": "edited after encryption"})
	assertTree(t, filepath.Join(root, "project(1)"), map[string]string{"file.txt": "original"})
}

func TestEncryptFolderWithSymlink(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "project")
	writeTestTree(t, src, map[string]string{"target.txt": "target content"})
	if err := os.Symlink("target.txt", filepath.Join(src, "link.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	require.NoError(t, encryptFolderWithPassword(src, testPassword, extractionProcessBar(t)))
	require.NoError(t, os.RemoveAll(src))
	require.NoError(t, decryptAndExtractTarWithPassword(src+".tar.age", testPassword, extractionProcessBar(t)))

	assertTree(t, src, map[string]string{"target.txt": "target content"})
}

func TestDecryptFolderWrongPasswordLeavesNoOutput(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "project")
	writeTestTree(t, src, map[string]string{"file.txt": "x"})
	require.NoError(t, encryptFolderWithPassword(src, testPassword, extractionProcessBar(t)))
	require.NoError(t, os.RemoveAll(src))

	err := decryptAndExtractTarWithPassword(src+".tar.age", "wrong", extractionProcessBar(t))
	require.Error(t, err)
	assert.NoDirExists(t, src)
}

// writeEncryptedTar builds a .tar.age file with arbitrary entry names, to test
// how decryption handles hostile archives.
func writeEncryptedTar(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	var tarData bytes.Buffer
	tw := tar.NewWriter(&tarData)
	for name, content := range entries {
		require.NoError(t, tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(content)),
			Typeflag: tar.TypeReg,
		}))
		_, err := tw.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())

	recipient, err := age.NewScryptRecipient(testPassword)
	require.NoError(t, err)
	out, err := os.Create(path)
	require.NoError(t, err)
	w, err := age.Encrypt(out, recipient)
	require.NoError(t, err)
	_, err = w.Write(tarData.Bytes())
	require.NoError(t, err)
	require.NoError(t, w.Close())
	require.NoError(t, out.Close())
}

func TestDecryptFolderRejectsPathTraversal(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	require.NoError(t, os.MkdirAll(work, 0o755))
	archive := filepath.Join(work, "evil.tar.age")
	writeEncryptedTar(t, archive, map[string]string{
		"evil/ok.txt":           "fine",
		"evil/../../escape.txt": "escaped",
		"../escape2.txt":        "escaped",
	})

	_ = decryptAndExtractTarWithPassword(archive, testPassword, extractionProcessBar(t))

	assert.NoFileExists(t, filepath.Join(root, "escape.txt"))
	assert.NoFileExists(t, filepath.Join(root, "escape2.txt"))
}
