package internal

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yorukot/superfile/src/internal/common"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// age's scrypt key derivation takes about a second by design.
const scryptTestTimeout = 10 * time.Second

func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

func TestEncryptDecryptViaHotkeys(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "secret.txt")
	utils.SetupFilesWithData(t, []byte("hotkey secret"), file)

	m := defaultTestModel(dir)
	p := NewTestTeaProgWithEventLoop(t, m)
	setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file)

	p.Send(ctrlKey('y'))
	require.Eventually(t, func() bool { return m.passwordModal.open }, DefaultTestTimeout, DefaultTestTick)
	assert.Equal(t, passwordOpEncrypt, m.passwordModal.operation)

	p.SendKey("pass with spaces")
	p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})

	encrypted := file + ".age"
	// The .age file is created as soon as encryption starts and filled while
	// streaming, so wait for the process to finish, not just for the file.
	require.Eventually(t, func() bool {
		_, err := os.Stat(encrypted)
		return err == nil && !m.processBarModel.HasRunningProcesses()
	}, scryptTestTimeout, DefaultTestTick, "file never got encrypted")
	assert.False(t, m.passwordModal.open)
	assert.Empty(t, m.passwordModal.textInput.Value(), "password must not stay in the modal")

	require.NoError(t, os.Remove(file))
	require.Eventually(t, func() bool {
		return m.getFocusedFilePanel().FindElementIndexByLocation(encrypted) != -1
	}, DefaultTestTimeout, DefaultTestTick, "encrypted file never showed up in the panel")
	setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), encrypted)

	p.Send(ctrlKey('u'))
	require.Eventually(t, func() bool { return m.passwordModal.open }, DefaultTestTimeout, DefaultTestTick)
	assert.Equal(t, passwordOpDecrypt, m.passwordModal.operation)

	p.SendKey("pass with spaces")
	p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})

	require.Eventually(t, func() bool {
		content, err := os.ReadFile(file)
		return err == nil && string(content) == "hotkey secret" && !m.processBarModel.HasRunningProcesses()
	}, scryptTestTimeout, DefaultTestTick, "file never got decrypted")
}

func TestDecryptHotkeyOnPlainFileShowsNotify(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "plain.txt")
	utils.SetupFilesWithData(t, []byte("not encrypted"), file)

	m := defaultTestModel(dir)
	p := NewTestTeaProgWithEventLoop(t, m)
	setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file)

	p.Send(ctrlKey('u'))
	require.Eventually(t, func() bool { return m.notifyModel.IsOpen() }, DefaultTestTimeout, DefaultTestTick,
		"user should be told why nothing happened")
	assert.False(t, m.passwordModal.open)
}

func TestPasswordModalEmptyPasswordAndCancel(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	utils.SetupFilesWithData(t, []byte("data"), file)

	m := defaultTestModel(dir)
	setFilePanelSelectedItemByLocation(t, m.getFocusedFilePanel(), file)

	require.Nil(t, m.getEncryptFileCmd())
	require.True(t, m.passwordModal.open)

	assert.Nil(t, m.executePasswordOperation(), "empty password must not start an operation")
	assert.True(t, m.passwordModal.open)
	assert.NotEmpty(t, m.passwordModal.errorMessage)

	m.passwordModal.textInput.SetValue("typed then cancelled")
	assert.Nil(t, m.passwordModalOpenKey(common.Hotkeys.CancelTyping[0]))
	assert.False(t, m.passwordModal.open)
	assert.Empty(t, m.passwordModal.textInput.Value())
	assert.NoFileExists(t, file+".age")
}
