package saves

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_KeepsTheNewestCopy(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)

	_, _, err = s.Open("user_1")
	require.ErrorIs(t, err, ErrNoSaves)

	v1, err := s.Put("user_1", strings.NewReader("first"))
	require.NoError(t, err)
	v2, err := s.Put("user_1", strings.NewReader("second"))
	require.NoError(t, err)
	assert.Greater(t, v2, v1)

	version, f, err := s.Open("user_1")
	require.NoError(t, err)

	defer f.Close()

	data, _ := io.ReadAll(f)

	assert.Equal(t, v2, version)
	assert.Equal(t, "second", string(data))

	files, _ := filepath.Glob(filepath.Join(s.dir, "user_1.*"))
	assert.Len(t, files, 1, "older copies and temporary files are gone")
}

// A copy over the limit is refused and the stored one stays.
func TestStore_RefusesACopyOverTheLimit(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 8)
	require.NoError(t, err)
	_, err = s.Put("user_1", strings.NewReader("small"))
	require.NoError(t, err)

	_, err = s.Put("user_1", strings.NewReader("much too large"))
	require.ErrorIs(t, err, ErrTooLarge)

	_, f, err := s.Open("user_1")
	require.NoError(t, err)

	defer f.Close()

	data, _ := io.ReadAll(f)
	assert.Equal(t, "small", string(data))

	tmp, _ := filepath.Glob(filepath.Join(s.dir, "*.tmp"))
	assert.Empty(t, tmp)
}

// Only player directory names reach the disk: no paths.
func TestStore_RefusesOtherNames(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)

	for _, user := range []string{"../user_1", "user_1/..", "user_x", "", "/etc/passwd"} {
		_, err := s.Put(user, strings.NewReader("x"))
		require.ErrorIs(t, err, ErrBadUser, user)
		_, _, err = s.Open(user)
		require.ErrorIs(t, err, ErrBadUser, user)
	}

	entries, _ := os.ReadDir(s.dir)
	assert.Empty(t, entries)
}

// Deleting a player removes every version of their copy, and only theirs.
func TestStore_Delete(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)

	for _, user := range []string{"user_1", "user_1", "user_12"} {
		_, putErr := s.Put(user, strings.NewReader("data"))
		require.NoError(t, putErr)
	}

	require.NoError(t, s.Delete("user_1"))
	_, _, err = s.Open("user_1")
	require.ErrorIs(t, err, ErrNoSaves)
	_, f, err := s.Open("user_12")
	require.NoError(t, err)
	f.Close()

	require.NoError(t, s.Delete("user_7"), "nothing to delete")
	assert.ErrorIs(t, s.Delete("../x"), ErrBadUser)
}

// The last copies stay, so a broken upload can be undone: an older one becomes the newest
// again without losing those in between.
func TestStore_KeepsVersionsAndRestores(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)
	s.KeepVersions(3)

	var vs []int64

	for _, data := range []string{"one", "two", "three", "four"} {
		v, putErr := s.Put("user_1", strings.NewReader(data))
		require.NoError(t, putErr)

		vs = append(vs, v)
	}

	list, err := s.Versions("user_1")
	require.NoError(t, err)
	require.Len(t, list, 3, "the oldest went")
	assert.Equal(t, vs[3], list[0].Version, "newest first")
	assert.Equal(t, int64(len("four")), list[0].Size)

	restored, err := s.Restore("user_1", vs[1])
	require.NoError(t, err)
	version, f, err := s.Open("user_1")
	require.NoError(t, err)

	data, _ := io.ReadAll(f)
	f.Close()
	assert.Equal(t, restored, version)
	assert.Equal(t, "two", string(data))

	_, err = s.Restore("user_1", vs[0])
	require.ErrorIs(t, err, ErrNoSaves, "dropped already")
	_, err = s.Versions("../etc")
	assert.ErrorIs(t, err, ErrBadUser)
}

// A player whose account invite deleted is marked in the directory; their station's final
// upload is not kept.
func TestStore_RefusesADeletedPlayer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s, err := NewStore(dir, 1<<20)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, DeletedMark("user_1")), nil, 0o600))

	_, err = s.Put("user_1", strings.NewReader("data"))
	require.ErrorIs(t, err, ErrDeleted)
	left, err := filepath.Glob(filepath.Join(dir, "user_1.*.tar.gz"))
	require.NoError(t, err)
	assert.Empty(t, left)

	_, err = s.Put("user_12", strings.NewReader("data"))
	assert.NoError(t, err, "another player is not marked")
}

// An upload in progress keeps no one from the player's copy: a station sends minutes of data at
// a pause, and the player's keys are read meanwhile.
func TestStore_ReadsWhileACopyComes(t *testing.T) {
	t.Parallel()
	s, err := NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)

	v1, err := s.PutSealed("user_1", strings.NewReader("first"), &ArchiveKeys{ArchiveVersion: 1})
	require.NoError(t, err)

	r, w := io.Pipe()
	put := make(chan int64)

	go func() {
		v, _ := s.PutSealed("user_1", r, &ArchiveKeys{ArchiveVersion: 2})
		put <- v
	}()

	_, _ = w.Write([]byte("sec")) // the upload has begun and waits for the rest

	read := make(chan int64)

	go func() {
		v, _, _ := s.Keys("user_1")
		read <- v
	}()

	select {
	case v := <-read:
		assert.Equal(t, v1, v, "the copy being sent is not the newest yet")
	case <-time.After(2 * time.Second):
		t.Fatal("Keys waits for the upload")
	}

	_, _ = w.Write([]byte("ond"))
	require.NoError(t, w.Close())

	v2 := <-put
	assert.Greater(t, v2, v1)

	version, keys, err := s.Keys("user_1")
	require.NoError(t, err)
	assert.Equal(t, v2, version)
	assert.Equal(t, uint64(2), keys.ArchiveVersion)
}
