package internal

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/pkg/utils"

	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

func TestZipSources(t *testing.T) {
	processBar := processbar.New()
	processBar.ListenForChannelUpdates()
	t.Cleanup(processBar.SendStopListeningMsgBlocking)
	tests := []struct {
		name                string
		setupFunc           func(t *testing.T, tempDir string) ([]string, error)
		expectedFiles       map[string]string
		expectErrorValidate bool
	}{
		{
			name: "multiple directories with subdirectories",
			setupFunc: func(t *testing.T, tempDir string) ([]string, error) {
				testDir1 := filepath.Join(tempDir, "testdir1")
				testDir2 := filepath.Join(tempDir, "testdir2")
				subDir := filepath.Join(testDir1, "subdir")
				utils.SetupDirectories(t, testDir1, testDir2, subDir)
				utils.SetupFilesWithData(t, []byte("Content of file1"), filepath.Join(testDir1, "file1.txt"))
				utils.SetupFilesWithData(t, []byte("Content of file2"), filepath.Join(subDir, "file2.txt"))
				utils.SetupFilesWithData(t, []byte("Content of file3"), filepath.Join(testDir2, "file3.txt"))

				return []string{testDir1, testDir2}, nil
			},

			// End for directory is always "/" regardless of windows and linux for zipReader library
			expectedFiles: map[string]string{
				"testdir1/":                                      "",
				filepath.Join("testdir1", "file1.txt"):           "Content of file1",
				filepath.Join("testdir1", "subdir") + "/":        "",
				filepath.Join("testdir1", "subdir", "file2.txt"): "Content of file2",
				"testdir2/":                            "",
				filepath.Join("testdir2", "file3.txt"): "Content of file3",
			},
			expectErrorValidate: false,
		},
		{
			name: "single file",
			setupFunc: func(t *testing.T, tempDir string) ([]string, error) {
				testFile := filepath.Join(tempDir, "single.txt")
				utils.SetupFilesWithData(t, []byte("Single file content"), testFile)
				return []string{testFile}, nil
			},
			expectedFiles: map[string]string{
				"single.txt": "Single file content",
			},
			expectErrorValidate: false,
		},
		{
			name: "empty list",
			setupFunc: func(_ *testing.T, _ string) ([]string, error) {
				return []string{}, nil
			},
			expectedFiles:       map[string]string{},
			expectErrorValidate: false,
		},
		{
			name: "non-existent source",
			setupFunc: func(_ *testing.T, _ string) ([]string, error) {
				return []string{"/non/existent/path"}, nil
			},
			expectedFiles:       nil,
			expectErrorValidate: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tempDir := t.TempDir()
			sources, err := tt.setupFunc(t, tempDir)
			if err != nil {
				t.Fatalf("Setup failed: %v", err)
			}

			targetZip := filepath.Join(tempDir, "test.zip")
			totalFiles, err := validateCompressOperation(sources)

			if tt.expectErrorValidate {
				require.Error(t, err, "zipSources should return error")
			} else {
				require.NoError(t, err, "validateCompressOperation should not return error")
			}

			err = zipSources(sources, totalFiles, targetZip, &processBar)

			if tt.expectErrorValidate {
				require.Error(t, err, "zipSources should return error")
				return
			}
			require.NoError(t, err, "zipSources should not return error")

			zipReader, err := zip.OpenReader(targetZip)
			require.NoError(t, err, "should be able to open ZIP file")
			defer zipReader.Close()
			validateZipExtraction(t, zipReader, tt.expectedFiles)
		})
	}
}

func validateZipExtraction(t *testing.T, zipReader *zip.ReadCloser, expectedFiles map[string]string) {
	require.Len(t, zipReader.File, len(expectedFiles), "ZIP should contain expected number of files")

	foundFiles := make(map[string]string)
	for _, file := range zipReader.File {
		foundFiles[file.Name] = ""
		if !strings.HasSuffix(file.Name, "/") {
			rc, err := file.Open()
			require.NoError(t, err, "should be able to open file %s in ZIP", file.Name)

			content, err := io.ReadAll(rc)
			rc.Close()
			require.NoError(t, err, "should be able to read file %s", file.Name)

			foundFiles[file.Name] = string(content)
		}
	}

	for expectedFile, expectedContent := range expectedFiles {
		foundContent, exists := foundFiles[expectedFile]
		require.True(t, exists, "expected file %s should be found in ZIP", expectedFile)
		if expectedContent != "" {
			require.Equal(t, expectedContent, foundContent, "content should match for file %s", expectedFile)
		}
	}

	for foundFile := range foundFiles {
		_, expected := expectedFiles[foundFile]
		require.True(t, expected, "unexpected file %s found in ZIP", foundFile)
	}
}

// checkingProcessBar runs a hook synchronously when a process update is sent, so a test
// can observe the archive at the moment the completion update is sent.
type checkingProcessBar struct {
	*processbar.Model
	onUpdate func(p processbar.Process)
}

func (b *checkingProcessBar) SendUpdateProcessMsg(p processbar.Process, blockingSend bool) error {
	b.onUpdate(p)
	return b.Model.SendUpdateProcessMsg(p, blockingSend)
}

func TestZipSourcesReportsSuccessAfterArchiveClosed(t *testing.T) {
	processBar := processbar.New()
	processBar.ListenForChannelUpdates()
	t.Cleanup(processBar.SendStopListeningMsgBlocking)
	tempDir := t.TempDir()
	srcDir := filepath.Join(tempDir, "srcdir")
	utils.SetupDirectories(t, srcDir)
	const fileCount = 100
	for i := range fileCount {
		filePath := filepath.Join(srcDir, fmt.Sprintf("file%03d.txt", i))
		utils.SetupFilesWithData(t, []byte("payload"), filePath)
	}
	targetZip := filepath.Join(tempDir, "out.zip")

	// The moment the process is reported Successful the archive on disk must already be
	// a valid zip: the hook runs when the completion update is sent, not later when a
	// listener gets around to reading it.
	reportedSuccess := false
	checking := &checkingProcessBar{
		Model: &processBar,
		onUpdate: func(p processbar.Process) {
			if p.State != processbar.Successful {
				return
			}
			reportedSuccess = true
			zipReader, err := zip.OpenReader(targetZip)
			require.NoError(t, err, "archive must be a valid zip when compression is reported successful")
			require.NoError(t, zipReader.Close())
		},
	}

	totalFiles, err := validateCompressOperation([]string{srcDir})
	require.NoError(t, err)
	require.Equal(t, fileCount, totalFiles)
	require.NoError(t, zipSources([]string{srcDir}, totalFiles, targetZip, checking))
	require.True(t, reportedSuccess, "compression must report a completion update")
}

func TestZipSourcesInvalidTarget(t *testing.T) {
	processBar := processbar.New()
	processBar.ListenForChannelUpdates()
	t.Cleanup(processBar.SendStopListeningMsgBlocking)
	tempDir := t.TempDir()
	testFile := filepath.Join(tempDir, "test.txt")
	err := os.WriteFile(testFile, []byte("test"), 0644)
	require.NoError(t, err, "should be able to create test file")

	invalidTarget := "/invalid/path/test.zip"
	totalFiles, err := validateCompressOperation([]string{testFile})
	require.NoError(t, err, "valid source generates error on validation")

	var finalState processbar.ProcessState = -1
	var finalErrMsg string
	checking := &checkingProcessBar{
		Model: &processBar,
		onUpdate: func(p processbar.Process) {
			finalState = p.State
			finalErrMsg = p.ErrorMsg
		},
	}
	err = zipSources([]string{testFile}, totalFiles, invalidTarget, checking)
	require.Error(t, err, "zipSources should return error for invalid target")
	require.Equal(t, processbar.Failed, finalState, "failed target must finalize the process")
	require.NotEmpty(t, finalErrMsg, "failed target must report the error")
}

func TestZipSourcesReturnsErrorWhenSourceDisappears(t *testing.T) {
	processBar := processbar.New()
	processBar.ListenForChannelUpdates()
	t.Cleanup(processBar.SendStopListeningMsgBlocking)
	tempDir := t.TempDir()
	keep := filepath.Join(tempDir, "keep.txt")
	gone := filepath.Join(tempDir, "gone.txt")
	utils.SetupFilesWithData(t, []byte("keep"), keep)
	utils.SetupFilesWithData(t, []byte("gone"), gone)
	totalFiles, err := validateCompressOperation([]string{keep, gone})
	require.NoError(t, err)
	require.NoError(t, os.Remove(gone))

	targetZip := filepath.Join(tempDir, "out.zip")
	var finalState processbar.ProcessState = -1
	var finalErrMsg string
	checking := &checkingProcessBar{
		Model: &processBar,
		onUpdate: func(p processbar.Process) {
			finalState = p.State
			finalErrMsg = p.ErrorMsg
		},
	}
	err = zipSources([]string{keep, gone}, totalFiles, targetZip, checking)
	require.Error(t, err, "zipSources should return an error when a source disappears")
	require.Equal(t, processbar.Failed, finalState, "failed source walk must finalize the process")
	require.NotEmpty(t, finalErrMsg, "failed source walk must report the error")
	_, statErr := os.Stat(targetZip)
	require.True(t, os.IsNotExist(statErr), "failed compression must remove the partial archive")
}

func TestGetZipArchiveName(t *testing.T) {
	t.Chdir(t.TempDir())

	tests := []struct {
		name string
		base string
		want string
	}{
		{name: "regular file", base: "test.txt", want: "test.zip"},
		{name: "document file", base: "test.doc", want: "test.zip"},
		{name: "dotfile", base: ".test", want: ".test.zip"},
		{name: "no extension", base: "test", want: "test.zip"},
		{name: "dotfile with extension", base: ".test.txt", want: ".test.zip"},
		{name: "dockerignore file", base: ".dockerignore", want: ".dockerignore.zip"},
		{name: "dockerignore with extension", base: ".dockerignore.old", want: ".dockerignore.zip"},
		{name: "two leading dots", base: "..test", want: "..test.zip"},
		{name: "three leading dots", base: "...test", want: "...test.zip"},
		{name: "multiple leading dots with extension", base: "..test.txt", want: "..test.zip"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getZipArchiveName(tt.base)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}

	t.Run("empty filename", func(t *testing.T) {
		_, err := getZipArchiveName("")
		require.ErrorContains(t, err, "empty filename to compress")
	})
}
