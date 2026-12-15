package sessions

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mkdir makes the directories of path under dir.
func mkdir(t *testing.T, dir, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, path), 0o700))
}

// The sign-in is not placed in a player's directory that is not there, nor where a folder takes
// a file's name or a file a folder's.
func TestPlaceSignIn_Fails(t *testing.T) {
	t.Parallel()

	files := SteamSignIn{Trusted: true, Files: map[string][]byte{"local.vdf": []byte("token")}}

	_, err := placeSignIn(filepath.Join(t.TempDir(), "none"), files)
	require.Error(t, err)

	notEmpty := t.TempDir()
	mkdir(t, notEmpty, "steam/local.vdf/x")
	_, err = placeSignIn(notEmpty, SteamSignIn{})
	require.Error(t, err, "a folder named local.vdf is not taken out")

	fileForFolder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(fileForFolder, "steam"), nil, 0o600))
	_, err = placeSignIn(fileForFolder, files)
	require.Error(t, err)

	folderForFile := t.TempDir()
	mkdir(t, folderForFile, "steam/local.vdf")
	_, err = placeSignIn(folderForFile, files)
	require.Error(t, err)

	_, _, err = readySignIn(ContainerSpec{Env: map[string]string{"GAME_LAUNCHER": "steam"}}, folderForFile, files)
	require.ErrorIs(t, err, ErrUserDirFailed)
}

// What Steam keeps is not read from a player's directory that is not there, from a folder in a
// file's place or from a file too large; an empty local.vdf is no sign-in.
func TestReadSignIn(t *testing.T) {
	t.Parallel()

	_, _, err := readSignIn(filepath.Join(t.TempDir(), "none"))
	require.Error(t, err)

	folder := t.TempDir()
	mkdir(t, folder, "steam/local.vdf")
	_, _, err = readSignIn(folder)
	require.ErrorIs(t, err, errBadSignIn)

	large := t.TempDir()
	mkdir(t, large, "steam")
	require.NoError(t, os.WriteFile(filepath.Join(large, "steam", "local.vdf"), make([]byte, maxSignInFile+1), 0o600))
	_, _, err = readSignIn(large)
	require.ErrorIs(t, err, errBadSignIn)

	empty := t.TempDir()
	mkdir(t, empty, "steam")
	require.NoError(t, os.WriteFile(filepath.Join(empty, "steam", "local.vdf"), nil, 0o600))
	files, _, err := readSignIn(empty)
	require.NoError(t, err)
	assert.Nil(t, files)
}

// A sign-in too large to send is given up; one with no browser to take it, or a browser that
// fails to, waits for a later try.
func TestSendSignIn(t *testing.T) {
	t.Parallel()

	s := &Service{log: slog.New(slog.DiscardHandler), senders: map[string]func([]byte) error{}}
	ctx := context.Background()

	assert.True(t, s.sendSignIn(ctx, "s1", map[string]string{"local.vdf": strings.Repeat("a", maxSignInMessage)}))
	assert.False(t, s.sendSignIn(ctx, "s1", map[string]string{"local.vdf": "a"}))

	s.senders["s1"] = func([]byte) error { return errors.New("closed") }
	assert.False(t, s.sendSignIn(ctx, "s1", map[string]string{"local.vdf": "a"}))
}

// Steam writes loginusers.vdf and config.vdf seconds after local.vdf: a change to any of the
// three is a new sign-in to send, or the hub keeps one without the account and Steam asks for the
// QR code in every session.
func TestSignInDigest_ChangesWithEveryFile(t *testing.T) {
	t.Parallel()

	base := map[string][]byte{
		"local.vdf":             []byte("token"),
		"config/loginusers.vdf": []byte(`"users" {}`),
		"config/config.vdf":     []byte("InstallConfigStore"),
	}
	digest := signInDigest(base)

	for _, name := range steamSignInFiles {
		changed := maps.Clone(base)

		changed[name] = append([]byte(nil), "changed"...)

		assert.NotEqual(t, digest, signInDigest(changed), name)
	}

	assert.Equal(t, digest, signInDigest(base), "the same files give the same digest")
}
