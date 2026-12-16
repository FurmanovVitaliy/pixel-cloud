package touchlayouts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()

	dir := t.TempDir()
	s, err := NewStore(dir)
	require.NoError(t, err)

	return s, dir
}

func TestStore_KeepsTheLastLayoutsOfEachPlayer(t *testing.T) {
	t.Parallel()

	s, dir := newStore(t)

	got, err := s.Get("user_1")
	require.NoError(t, err)
	assert.Nil(t, got, "a player who kept none has none")

	require.NoError(t, s.Put("user_1", []byte(`{"v":1,"active":0}`)))
	require.NoError(t, s.Put("user_1", []byte(` {"v":1,"active":2} `)))
	require.NoError(t, s.Put("user_2", []byte(`{"v":1}`)))

	got, err = s.Get("user_1")
	require.NoError(t, err)
	assert.JSONEq(t, `{"v":1,"active":2}`, string(got))

	// Beside the saves, in their backup, and the saves store sees no copy of its own in them.
	assert.FileExists(t, filepath.Join(dir, Dir, "user_1.json"))
	entries, err := os.ReadDir(filepath.Join(dir, Dir))
	require.NoError(t, err)
	assert.Len(t, entries, 2, "no temporary file stays")

	require.NoError(t, s.Delete("user_1"))
	require.NoError(t, s.Delete("user_1"), "deleting nothing is no error")
	got, err = s.Get("user_1")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestStore_RefusesWhatIsNotAPlayersLayouts(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)

	for _, bad := range []string{``, `[]`, `"x"`, `{"v":`, `null`, `{"a":"` + strings.Repeat("x", MaxBytes) + `"}`} {
		require.ErrorIs(t, s.Put("user_1", []byte(bad)), ErrBadLayouts, bad)
	}

	for _, user := range []string{"", "user_", "../user_1", "user_1/../x", "admin"} {
		require.ErrorIs(t, s.Put(user, []byte(`{}`)), ErrBadUser, user)
		_, err := s.Get(user)
		require.ErrorIs(t, err, ErrBadUser, user)
		require.ErrorIs(t, s.Delete(user), ErrBadUser, user)
	}
}

func TestStore_KeepsNothingOfADeletedAccount(t *testing.T) {
	t.Parallel()

	s, dir := newStore(t)

	require.NoError(t, os.WriteFile(filepath.Join(dir, saves.DeletedMark("user_7")), nil, 0o600))
	require.ErrorIs(t, s.Put("user_7", []byte(`{}`)), ErrDeleted)
	assert.NoFileExists(t, filepath.Join(dir, Dir, "user_7.json"))
}

func TestStore_GoesWithThePlayersSaves(t *testing.T) {
	t.Parallel()

	s, dir := newStore(t)
	copies, err := saves.NewStore(dir, 1<<20)
	require.NoError(t, err)

	require.NoError(t, s.Put("user_3", []byte(`{}`)))
	require.NoError(t, s.Put("user_4", []byte(`{}`)))
	require.NoError(t, copies.Delete("user_3"))

	got, err := s.Get("user_3")
	require.NoError(t, err)
	assert.Nil(t, got, "an account's deletion takes its layouts")
	got, err = s.Get("user_4")
	require.NoError(t, err)
	assert.NotNil(t, got)
}

func TestStore_FailsWhereTheDiskDoes(t *testing.T) {
	t.Parallel()

	// A file where the saves directory goes: no store.
	file := filepath.Join(t.TempDir(), "saves")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	_, err := NewStore(file)
	require.Error(t, err)

	// Its directory gone under it: nothing is kept.
	s, dir := newStore(t)
	require.NoError(t, os.RemoveAll(filepath.Join(dir, Dir)))
	require.Error(t, s.Put("user_1", []byte(`{}`)))
}
