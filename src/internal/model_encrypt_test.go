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
	"github.com/yorukot/superfile/src/internal/ui/processbar"
	"github.com/yorukot/superfile/src/pkg/utils"
)

// age's scrypt key derivation takes about a second by design.
const scryptTestTimeout = 10 * time.Second

func ctrlKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl}
}

// successfulProcessCount counts finished operations in the process bar. A
// process only becomes Successful after its output is fully written, unlike the
// output file, which exists as soon as streaming starts.
func successfulProcessCount(m *model) int {
	count := 0
	for _, proc := range m.processBarModel.GetProcessesSlice() {
		if proc.State == processbar.Successful {
			count++
		}
	}
	return count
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
	require.Eventually(t, func() bool {
		return successfulProcessCount(m) == 1
	}, scryptTestTimeout, DefaultTestTick, "file never got encrypted")
	require.FileExists(t, encrypted)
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
		return successfulProcessCount(m) == 2
	}, scryptTestTimeout, DefaultTestTick, "file never got decrypted")
	content, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "hotkey secret", string(content))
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
