package saves

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_ErrorBranchesAndMonotonicVersions(t *testing.T) {
	t.Parallel()

	base := t.TempDir()

	// NewStore fails when path is an existing file
	blocker := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
	_, err := NewStore(blocker, 1024)
	require.Error(t, err)

	dir := filepath.Join(base, "saves")
	s, err := NewStore(dir, 1024)
	require.NoError(t, err)
	s.KeepVersions(5)

	// Bad user rejected across methods
	_, _, err = s.Keys("bad")
	require.ErrorIs(t, err, ErrBadUser)
	require.ErrorIs(t, s.AddWrap("bad", 1, "d1", []byte("w")), ErrBadUser)
	require.ErrorIs(t, s.RemoveWrap("bad", "d1"), ErrBadUser)
	_, err = s.Restore("bad", 1)
	require.ErrorIs(t, err, ErrBadUser)

	// Keys on user with no saves
	_, _, err = s.Keys("user_99")
	require.ErrorIs(t, err, ErrNoSaves)

	// Pre-create a future version so monotonic version bump triggers (old[last] + 1)
	futureVer := time.Now().Add(time.Hour).UnixNano()
	require.NoError(t, os.WriteFile(s.path("user_1", futureVer), []byte("plain"), 0o600))

	nextVer, err := s.Put("user_1", strings.NewReader("newer-plain"))
	require.NoError(t, err)
	assert.Equal(t, futureVer+1, nextVer)

	// Sealed copy alongside plain copy: RemoveWrap skips plain copies and copies without the device
	sealedVer, err := s.PutSealed("user_2", strings.NewReader("sealed"), &ArchiveKeys{
		ArchiveVersion: 1,
		Wraps:          map[string][]byte{"d1": []byte("w1")},
	})
	require.NoError(t, err)
	// Also place an older plain file for user_2 to exercise RemoveWrap's nil-keys skip
	require.NoError(t, os.WriteFile(s.path("user_2", 100), []byte("old-plain"), 0o600))
	require.NoError(t, s.RemoveWrap("user_2", "other-device"))

	// Corrupt keys JSON surfaces errors in Keys, AddWrap, RemoveWrap, Restore, OpenSealed
	require.NoError(t, os.WriteFile(s.keysPath("user_2", sealedVer), []byte("{corrupt"), 0o600))
	_, _, err = s.Keys("user_2")
	require.Error(t, err)
	require.Error(t, s.AddWrap("user_2", sealedVer, "d2", []byte("w2")))
	require.Error(t, s.RemoveWrap("user_2", "d1"))
	_, err = s.Restore("user_2", sealedVer)
	require.Error(t, err)
	_, _, _, err = s.OpenSealed("user_2")
	require.Error(t, err)

	// Unreadable keys file and unreadable tar.gz
	unreadableKeys := s.keysPath("user_2", sealedVer)
	require.NoError(t, os.Chmod(unreadableKeys, 0o000))
	t.Cleanup(func() { _ = os.Chmod(unreadableKeys, 0o600) })

	_, _, err = s.Keys("user_2")
	require.Error(t, err)

	unreadableTar := s.path("user_1", nextVer)
	require.NoError(t, os.Chmod(unreadableTar, 0o000))
	t.Cleanup(func() { _ = os.Chmod(unreadableTar, 0o600) })

	_, err = s.Restore("user_1", nextVer)
	require.Error(t, err)
	require.NoError(t, os.Chmod(unreadableTar, 0o600))

	// Read-only store dir fails CreateTemp in PutSealed, Restore, and store->writeKeys
	outside := filepath.Join(base, "outside.tmp")
	require.NoError(t, os.WriteFile(outside, []byte("x"), 0o600))
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	_, err = s.Put("user_1", strings.NewReader("fail"))
	require.Error(t, err)
	_, err = s.Restore("user_1", nextVer)
	require.Error(t, err)
	_, err = s.store("user_3", outside, &ArchiveKeys{ArchiveVersion: 1, Wraps: map[string][]byte{"d": []byte("w")}})
	require.Error(t, err)
	require.NoError(t, os.Chmod(dir, 0o700))

	// Malformed glob pattern in dir path exercises versions() error propagation
	badGlobDir := filepath.Join(base, "[unclosed")
	badStore, err := NewStore(badGlobDir, 1024)
	require.NoError(t, err)
	_, _, err = badStore.Keys("user_1")
	require.Error(t, err)
	require.Error(t, badStore.AddWrap("user_1", 1, "d", []byte("w")))
	require.Error(t, badStore.RemoveWrap("user_1", "d"))
	_, err = badStore.Versions("user_1")
	require.Error(t, err)
	_, _, _, err = badStore.OpenSealed("user_1")
	require.Error(t, err)
	require.Error(t, badStore.Delete("user_1"))
}
