package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Logs that are not there, or a folder the station cannot read, keep nothing; a place for
// them the station cannot clear or make is an error.
func TestKeepLogs_Fails(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root reads and writes anywhere")
	}

	base := t.TempDir()
	logs := filepath.Join(base, "logs")
	require.NoError(t, os.Mkdir(logs, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(logs, "game.log"), []byte("game"), 0o600))

	require.Error(t, keepLogs(filepath.Join(base, "none"), filepath.Join(base, "kept")))

	closed := filepath.Join(base, "closed")
	require.NoError(t, os.Mkdir(closed, 0))
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	require.Error(t, keepLogs(closed, filepath.Join(base, "kept")))

	kept := filepath.Join(base, "kept")
	locked := filepath.Join(kept, "locked")
	require.NoError(t, os.MkdirAll(locked, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(locked, "f"), nil, 0o600))
	require.NoError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	require.Error(t, keepLogs(logs, kept), "the last logs cannot be cleared")

	readOnly := filepath.Join(base, "ro")
	require.NoError(t, os.Mkdir(readOnly, 0o500))
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o700) })
	require.Error(t, keepLogs(logs, filepath.Join(readOnly, "kept")), "no place for them")

	unreadable := filepath.Join(base, "unreadable")
	require.NoError(t, os.Mkdir(unreadable, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(unreadable, "game.log"), []byte("game"), 0))
	require.Error(t, keepLogs(unreadable, filepath.Join(base, "kept2")), "a log it cannot open")
}

// At most keptLogFiles logs are kept.
func TestKeepLogs_KeepsSoManyFiles(t *testing.T) {
	t.Parallel()

	src, dst := filepath.Join(t.TempDir(), "logs"), filepath.Join(t.TempDir(), "kept")
	require.NoError(t, os.Mkdir(src, 0o700))

	for i := range keptLogFiles + 3 {
		require.NoError(t, os.WriteFile(filepath.Join(src, fmt.Sprintf("%02d.log", i)), nil, 0o600))
	}

	require.NoError(t, keepLogs(src, dst))

	entries, err := os.ReadDir(dst)
	require.NoError(t, err)
	assert.Len(t, entries, keptLogFiles)
}
