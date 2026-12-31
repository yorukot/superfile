package internal

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/yorukot/superfile/src/internal/ui/processbar"
)

const (
	ageExtension    = ".age"
	tarAgeExtension = ".tar.age"

	// Decrypted output is only readable by the current user.
	decryptedFileMode = 0o600
	decryptedDirMode  = 0o700
)

// hasSuffixFold reports whether s ends with suffix, ignoring case.
func hasSuffixFold(s, suffix string) bool {
	return len(s) >= len(suffix) && strings.EqualFold(s[len(s)-len(suffix):], suffix)
}

// trimSuffixFold removes suffix from s, ignoring case. s is returned unchanged
// if it does not end with suffix.
func trimSuffixFold(s, suffix string) string {
	if !hasSuffixFold(s, suffix) {
		return s
	}
	return s[:len(s)-len(suffix)]
}

func markProcessFailed(processBar *processbar.Model, p processbar.Process, errorMsg string) {
	p.State = processbar.Failed
	p.ErrorMsg = errorMsg
	p.DoneTime = time.Now()
	if err := processBar.SendUpdateProcessMsg(p, true); err != nil {
		slog.Error("Failed to send process update", "error", err)
	}
}

func markProcessSuccessful(processBar *processbar.Model, p processbar.Process) {
	p.State = processbar.Successful
	p.Done = p.Total
	p.DoneTime = time.Now()
	if err := processBar.SendUpdateProcessMsg(p, true); err != nil {
		slog.Error("Failed to send process update", "error", err)
	}
}

// decryptErrorMsg returns a short message for the process bar.
func decryptErrorMsg(err error) string {
	var noMatch *age.NoIdentityMatchError
	if errors.As(err, &noMatch) {
		return "Wrong password"
	}
	return "Decryption failed"
}

// writeEncryptedFile creates outputPath and streams the age-encrypted output of
// writePlaintext into it, so the data is never held in memory as a whole.
// The output file is removed if anything fails, so no partial file is left behind.
func writeEncryptedFile(outputPath, password string, writePlaintext func(io.Writer) error) (err error) {
	recipient, err := age.NewScryptRecipient(password)
	if err != nil {
		return fmt.Errorf("failed to create encryption key: %w", err)
	}

	// O_EXCL: never overwrite a file that appeared after renameIfDuplicate.
	out, err := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, decryptedFileMode)
	if err != nil {
		return fmt.Errorf("failed to create encrypted file: %w", err)
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("failed to close encrypted file: %w", closeErr)
		}
		if err != nil {
			if removeErr := os.Remove(outputPath); removeErr != nil {
				slog.Error("Failed to remove partial encrypted file", "path", outputPath, "error", removeErr)
			}
		}
	}()

	encrypter, err := age.Encrypt(out, recipient)
	if err != nil {
		return fmt.Errorf("failed to create encryption writer: %w", err)
	}
	if err = writePlaintext(encrypter); err != nil {
		return err
	}
	// Close flushes the last chunk; the file is incomplete without it.
	if err = encrypter.Close(); err != nil {
		return fmt.Errorf("failed to finalize encryption: %w", err)
	}
	return nil
}

// openDecrypter opens an age-encrypted file and checks the password. It fails
// before any output is created when the password is wrong.
func openDecrypter(srcPath, password string) (io.Reader, *os.File, error) {
	identity, err := age.NewScryptIdentity(password)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create decryption key: %w", err)
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open encrypted file: %w", err)
	}
	decrypter, err := age.Decrypt(src, identity)
	if err != nil {
		if closeErr := src.Close(); closeErr != nil {
			slog.Error("Failed to close encrypted file", "path", srcPath, "error", closeErr)
		}
		return nil, nil, fmt.Errorf("failed to decrypt (wrong password?): %w", err)
	}
	return decrypter, src, nil
}

// encryptFileWithPassword encrypts a single file to <file>.age using an age passphrase
func encryptFileWithPassword(srcPath, password string, processBar *processbar.Model) error {
	if _, err := os.Stat(srcPath); err != nil {
		return fmt.Errorf("cannot access source file: %w", err)
	}

	outputPath, err := renameIfDuplicate(srcPath + ageExtension)
	if err != nil {
		return fmt.Errorf("failed to generate unique filename: %w", err)
	}

	p, err := processBar.SendAddProcessMsg(filepath.Base(srcPath), processbar.OpEncrypt, 1, true)
	if err != nil {
		return fmt.Errorf("cannot spawn process: %w", err)
	}

	err = writeEncryptedFile(outputPath, password, func(w io.Writer) error {
		src, openErr := os.Open(srcPath)
		if openErr != nil {
			return fmt.Errorf("failed to open source file: %w", openErr)
		}
		defer src.Close()
		if _, copyErr := io.Copy(w, src); copyErr != nil {
			return fmt.Errorf("failed to encrypt data: %w", copyErr)
		}
		return nil
	})
	if err != nil {
		markProcessFailed(processBar, p, "Encryption failed")
		return err
	}

	markProcessSuccessful(processBar, p)
	return nil
}

// encryptFolderWithPassword streams a tar archive of the folder into <folder>.tar.age.
// Only regular files and directories are archived; symlinks and special files are skipped.
func encryptFolderWithPassword(srcPath, password string, processBar *processbar.Model) error {
	info, err := os.Stat(srcPath)
	if err != nil {
		return fmt.Errorf("cannot access source directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source is not a directory: %s", srcPath)
	}

	fileCount, err := countFiles(srcPath)
	if err != nil {
		slog.Error("Error counting files", "error", err)
	}
	fileCount = max(fileCount, 1)

	outputPath, err := renameIfDuplicate(srcPath + tarAgeExtension)
	if err != nil {
		return fmt.Errorf("failed to generate unique filename: %w", err)
	}

	p, err := processBar.SendAddProcessMsg(filepath.Base(srcPath), processbar.OpEncrypt, fileCount, true)
	if err != nil {
		return fmt.Errorf("cannot spawn process: %w", err)
	}

	err = writeEncryptedFile(outputPath, password, func(w io.Writer) error {
		tarWriter := tar.NewWriter(w)
		if walkErr := writeFolderToTar(tarWriter, srcPath, processBar, &p); walkErr != nil {
			return fmt.Errorf("failed to create tar archive: %w", walkErr)
		}
		if closeErr := tarWriter.Close(); closeErr != nil {
			return fmt.Errorf("failed to finalize tar archive: %w", closeErr)
		}
		return nil
	})
	if err != nil {
		markProcessFailed(processBar, p, "Encryption failed")
		return err
	}

	markProcessSuccessful(processBar, p)
	return nil
}

// writeFolderToTar adds srcPath and its contents to tarWriter. Entry names are
// relative to the parent of srcPath, so the archive has the folder as its root.
func writeFolderToTar(tarWriter *tar.Writer, srcPath string, processBar *processbar.Model,
	p *processbar.Process) error {
	srcParentDir := filepath.Dir(srcPath)
	return filepath.Walk(srcPath, func(itemPath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			p.CurrentFile = filepath.Base(itemPath)
			p.Done++
			processBar.TrySendingUpdateProcessMsg(*p)
		}

		if !info.IsDir() && !info.Mode().IsRegular() {
			slog.Warn("Skipping non-regular file while encrypting folder", "path", itemPath, "mode", info.Mode())
			return nil
		}

		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		relPath, err := filepath.Rel(srcParentDir, itemPath)
		if err != nil {
			return err
		}
		// Tar entry names always use forward slashes.
		header.Name = filepath.ToSlash(relPath)

		if err := tarWriter.WriteHeader(header); err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		return copyFileToTar(tarWriter, itemPath)
	})
}

// copyFileToTar copies one file into the tar and closes it right away, so a
// large folder does not keep a file descriptor open per file.
func copyFileToTar(tarWriter *tar.Writer, filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(tarWriter, file)
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// decryptFileWithPassword decrypts <file>.age back to <file>, choosing a new name
// if <file> already exists
func decryptFileWithPassword(srcPath, password string, processBar *processbar.Model) (err error) {
	if !hasSuffixFold(srcPath, ageExtension) {
		return errors.New("file does not have .age extension")
	}

	outputPath, err := renameIfDuplicate(trimSuffixFold(srcPath, ageExtension))
	if err != nil {
		return fmt.Errorf("failed to generate unique filename: %w", err)
	}

	p, err := processBar.SendAddProcessMsg(filepath.Base(srcPath), processbar.OpDecrypt, 1, true)
	if err != nil {
		return fmt.Errorf("cannot spawn process: %w", err)
	}
	defer func() {
		if err != nil {
			markProcessFailed(processBar, p, decryptErrorMsg(err))
		}
	}()

	decrypter, src, err := openDecrypter(srcPath, password)
	if err != nil {
		return err
	}
	defer src.Close()

	if err = writeDecryptedFile(outputPath, decrypter); err != nil {
		return err
	}

	markProcessSuccessful(processBar, p)
	return nil
}

// writeDecryptedFile streams r into a new file at outputPath. If the stream
// fails part way (for example a corrupted file), the partial file is removed.
func writeDecryptedFile(outputPath string, r io.Reader) (err error) {
	out, err := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, decryptedFileMode)
	if err != nil {
		return fmt.Errorf("failed to create decrypted file: %w", err)
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("failed to close decrypted file: %w", closeErr)
		}
		if err != nil {
			if removeErr := os.Remove(outputPath); removeErr != nil {
				slog.Error("Failed to remove partial decrypted file", "path", outputPath, "error", removeErr)
			}
		}
	}()

	if _, err = io.Copy(out, r); err != nil {
		return fmt.Errorf("failed to decrypt data: %w", err)
	}
	return nil
}

// decryptAndExtractTarWithPassword decrypts <folder>.tar.age and extracts it into
// a new directory. It never writes into an existing directory: if <folder> exists,
// a new name such as <folder>(1) is used.
func decryptAndExtractTarWithPassword(srcPath, password string, processBar *processbar.Model) (err error) {
	if !hasSuffixFold(srcPath, tarAgeExtension) {
		return errors.New("file does not have .tar.age extension")
	}

	p, err := processBar.SendAddProcessMsg(filepath.Base(srcPath), processbar.OpDecrypt, 1, true)
	if err != nil {
		return fmt.Errorf("cannot spawn process: %w", err)
	}
	defer func() {
		if err != nil {
			markProcessFailed(processBar, p, decryptErrorMsg(err))
		}
	}()

	// Check the password before creating the output directory.
	decrypter, src, err := openDecrypter(srcPath, password)
	if err != nil {
		return err
	}
	defer src.Close()

	outputDir, err := renameIfDuplicate(trimSuffixFold(srcPath, tarAgeExtension))
	if err != nil {
		return fmt.Errorf("failed to generate unique directory name: %w", err)
	}
	if err = os.Mkdir(outputDir, decryptedDirMode); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}
	defer func() {
		if err != nil {
			if removeErr := os.RemoveAll(outputDir); removeErr != nil {
				slog.Error("Failed to remove partial output directory", "path", outputDir, "error", removeErr)
			}
		}
	}()

	if err = extractTar(tar.NewReader(decrypter), outputDir, processBar, &p); err != nil {
		return err
	}

	p.CurrentFile = filepath.Base(srcPath)
	markProcessSuccessful(processBar, p)
	return nil
}

// tarEntryTarget maps a tar entry name to a path inside outputDir. The archive's
// top-level folder is replaced by outputDir. ok is false for the top-level folder
// itself and for any name that would end up outside outputDir.
func tarEntryTarget(outputDir, name string, isDir bool) (string, bool) {
	cleaned := path.Clean("/" + name)[1:]
	if cleaned == "" {
		return "", false
	}
	if _, rest, found := strings.Cut(cleaned, "/"); found {
		cleaned = rest
	} else if isDir {
		// The top-level folder itself: outputDir already stands for it.
		return "", false
	}

	target := filepath.Join(outputDir, filepath.FromSlash(cleaned))
	rel, err := filepath.Rel(outputDir, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return target, true
}

func extractTar(tarReader *tar.Reader, outputDir string, processBar *processbar.Model,
	p *processbar.Process) error {
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("failed to read tar archive: %w", err)
		}

		target, ok := tarEntryTarget(outputDir, header.Name, header.Typeflag == tar.TypeDir)
		if !ok {
			if header.Typeflag != tar.TypeDir {
				slog.Warn("Skipping unsafe tar entry", "name", header.Name)
			}
			continue
		}

		p.CurrentFile = path.Base(header.Name)
		processBar.TrySendingUpdateProcessMsg(*p)

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, decryptedDirMode); err != nil {
				return fmt.Errorf("failed to create directory: %w", err)
			}
		case tar.TypeReg:
			if err := extractTarFile(tarReader, target); err != nil {
				return err
			}
		default:
			slog.Warn("Skipping unsupported tar entry", "name", header.Name, "type", header.Typeflag)
		}
	}
}

func extractTarFile(r io.Reader, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), decryptedDirMode); err != nil {
		return fmt.Errorf("failed to create parent directory: %w", err)
	}
	// Mode 0600 instead of the tar header mode: decrypted data stays private.
	// O_TRUNC so a repeated entry is not left with stale trailing bytes.
	outFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, decryptedFileMode)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	_, copyErr := io.Copy(outFile, r)
	closeErr := outFile.Close()
	if copyErr != nil {
		return fmt.Errorf("failed to extract file: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("failed to close extracted file: %w", closeErr)
	}
	return nil
}
