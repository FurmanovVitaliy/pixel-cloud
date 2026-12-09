package saves

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A sealed copy keeps its keys beside it and loses them with itself; a plain copy has none.
func TestStore_SealedCopyKeepsItsKeys(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)
	s.KeepVersions(2)

	plain, err := s.Put("user_1", strings.NewReader("plain"))
	require.NoError(t, err)

	_, keys, err := s.Keys("user_1")
	require.NoError(t, err)
	assert.Nil(t, keys, "a plain copy has no keys")

	first := &ArchiveKeys{ArchiveVersion: 1, Wraps: map[string][]byte{"phone": []byte("w1")}}
	v1, err := s.PutSealed("user_1", strings.NewReader("sealed 1"), first)
	require.NoError(t, err)

	version, keys, err := s.Keys("user_1")
	require.NoError(t, err)
	assert.Equal(t, v1, version)
	assert.Equal(t, first, keys)

	// The first sealed copy takes the plain one away.
	assert.NoFileExists(t, s.path("user_1", plain))

	second := &ArchiveKeys{ArchiveVersion: 2, Wraps: map[string][]byte{"phone": []byte("w2")}}
	_, err = s.PutSealed("user_1", strings.NewReader("sealed 2"), second)
	require.NoError(t, err)

	files, _ := filepath.Glob(filepath.Join(s.dir, "user_1.*"))
	assert.Len(t, files, 4, "two copies and their keys")

	// A restored copy is newest again with the keys it had.
	_, err = s.Restore("user_1", v1)
	require.NoError(t, err)
	_, keys, err = s.Keys("user_1")
	require.NoError(t, err)
	assert.Equal(t, first, keys)

	require.NoError(t, s.Delete("user_1"))
	files, _ = filepath.Glob(filepath.Join(s.dir, "user_1.*"))
	assert.Empty(t, files, "copies and keys are gone")
}

// Every plain copy of the player goes with the first sealed one, not only those past keep.
func TestStore_FirstSealedCopyTakesThePlainOnes(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)
	s.KeepVersions(5)

	for range 3 {
		_, err = s.Put("user_1", strings.NewReader("plain"))
		require.NoError(t, err)
	}

	_, err = s.Put("user_2", strings.NewReader("another player's"))
	require.NoError(t, err)

	sealed, err := s.PutSealed("user_1", strings.NewReader("sealed"), &ArchiveKeys{ArchiveVersion: 1, Wraps: map[string][]byte{"phone": []byte("w")}})
	require.NoError(t, err)

	versions, err := s.Versions("user_1")
	require.NoError(t, err)
	require.Len(t, versions, 1)
	assert.Equal(t, sealed, versions[0].Version)

	others, err := s.Versions("user_2")
	require.NoError(t, err)
	assert.Len(t, others, 1, "only the player's own copies go")
}

// An added device gets a wrap of the newest copy only while it is still the newest; a revoked one
// loses its wraps of every copy.
func TestStore_DeviceWraps(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)
	s.KeepVersions(2)

	v1, err := s.PutSealed("user_1", strings.NewReader("1"), &ArchiveKeys{ArchiveVersion: 1, Wraps: map[string][]byte{"phone": []byte("a")}})
	require.NoError(t, err)
	v2, err := s.PutSealed("user_1", strings.NewReader("2"), &ArchiveKeys{ArchiveVersion: 2, Wraps: map[string][]byte{"phone": []byte("b")}})
	require.NoError(t, err)

	require.ErrorIs(t, s.AddWrap("user_1", v1, "laptop", []byte("x")), ErrNoSaves, "not the newest copy any more")
	require.NoError(t, s.AddWrap("user_1", v2, "laptop", []byte("c")))

	_, keys, err := s.Keys("user_1")
	require.NoError(t, err)
	assert.Equal(t, map[string][]byte{"phone": []byte("b"), "laptop": []byte("c")}, keys.Wraps)

	require.NoError(t, s.RemoveWrap("user_1", "phone"))

	for _, v := range []int64{v1, v2} {
		kept, readErr := s.readKeys("user_1", v)
		require.NoError(t, readErr)
		assert.NotContains(t, kept.Wraps, "phone")
	}

	plainStore, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)
	vp, err := plainStore.Put("user_1", strings.NewReader("plain"))
	require.NoError(t, err)
	require.ErrorIs(t, plainStore.AddWrap("user_1", vp, "laptop", []byte("c")), ErrNoSaves, "a plain copy has no keys to add to")
}
