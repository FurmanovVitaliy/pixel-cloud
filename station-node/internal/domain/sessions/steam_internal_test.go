package sessions

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// A session's Steam folder is not made where the station cannot write, nor shared with a group
// the station is not in, nor over a leftover it cannot remove.
func TestMakeSteamSessionDir_Fails(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	s := &Service{log: slog.New(slog.DiscardHandler)}

	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	s.cfg.SteamDir = file
	_, err := s.makeSteamSessionDir("s1", nil)
	require.Error(t, err, "the Steam folder is a file")

	s.cfg.SteamDir = t.TempDir()
	s.cfg.GameUID, s.cfg.GameGID = os.Getuid()+1, 0
	_, err = s.makeSteamSessionDir("s1", nil)
	require.Error(t, err, "root's group is not the station's")

	s.cfg.GameGID = os.Getgid()
	readOnly := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(readOnly, steamSessionsDir), 0o550))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(readOnly, steamSessionsDir), 0o750) })

	s.cfg.SteamDir = readOnly
	_, err = s.makeSteamSessionDir("s1", nil)
	require.Error(t, err, "no folder for the session")

	stuck := t.TempDir()
	locked := filepath.Join(stuck, steamSessionsDir, "s1", "locked")
	require.NoError(t, os.MkdirAll(locked, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(locked, "f"), nil, 0o600))
	require.NoError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	s.cfg.SteamDir = stuck
	_, err = s.makeSteamSessionDir("s1", nil)
	require.Error(t, err, "a leftover it cannot remove")
}

// A second ask for an update while one is asked for is the same ask.
func TestWantSteam_Once(t *testing.T) {
	t.Parallel()

	s := &Service{steamWanted: make(chan struct{}, 1)}
	s.wantSteam()
	s.wantSteam()
	require.Len(t, s.steamWanted, 1)
}

// Old clients are not looked for in a folder that is not there.
func TestRemoveOldSteamClients_NoFolder(t *testing.T) {
	t.Parallel()

	(&Service{}).removeOldSteamClients(filepath.Join(t.TempDir(), "none"), "1")
}

// A session whose Steam folder cannot be made gets no Steam.
func TestPrepareSteamSession_NoFolder(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	steamDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(steamDir, steamClientDir, "1"), 0o755))
	require.NoError(t, os.Symlink("1", filepath.Join(steamDir, steamClientDir, steamCurrent)))
	require.NoError(t, os.Mkdir(filepath.Join(steamDir, steamSessionsDir), 0o550))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(steamDir, steamSessionsDir), 0o750) })

	s := &Service{log: slog.New(slog.DiscardHandler)}
	s.cfg.SteamDir = steamDir

	_, err := s.prepareSteamSession(context.Background(), "s1", t.TempDir(), 620)
	require.Error(t, err)
}
