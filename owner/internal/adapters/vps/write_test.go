package vps

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sum(text string) string {
	s := sha256.Sum256([]byte(text))
	return hex.EncodeToString(s[:])
}

// runWrite runs the VPS's write command here, on a file of the test's.
func runWrite(t *testing.T, path, old, next, stdin string) error {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "sh", "-c", WriteConfigCommand(path, sum(old), sum(next)))
	cmd.Stdin = strings.NewReader(stdin)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return &exec.ExitError{ProcessState: cmd.ProcessState, Stderr: out}
	}

	return nil
}

func TestWriteConfig_ReplacesTheWholeFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "wg0.conf")
	require.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))
	require.NoError(t, runWrite(t, path, "old\n", "new\n", "new\n"))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "new\n", string(data))
	assert.NoFileExists(t, path+".new")
}

// A write cut short, as when ssh is killed, leaves the configuration as it was: WireGuard on the
// next boot of the VPS is the owner's only way in (review I2).
func TestWriteConfig_CutShortChangesNothing(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "wg0.conf")
	require.NoError(t, os.WriteFile(path, []byte("old\n"), 0o600))

	next := "[Interface]\nAddress = 10.0.0.1/24\n"
	require.Error(t, runWrite(t, path, "old\n", next, next[:10]))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "old\n", string(data))
	assert.NoFileExists(t, path+".new")
}

// A configuration changed since it was read, by another tab or the command line, is not
// overwritten: one of the two peers would be lost (review I3).
func TestWriteConfig_ChangedSinceReadIsNotOverwritten(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "wg0.conf")
	require.NoError(t, os.WriteFile(path, []byte("old + another peer\n"), 0o600))
	err := runWrite(t, path, "old\n", "new\n", "new\n")
	require.Error(t, err)
	assert.Contains(t, string(func() *exec.ExitError {
		target := &exec.ExitError{}
		_ = errors.As(err, &target)

		return target
	}().Stderr), "changed")

	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, "old + another peer\n", string(data))
}
