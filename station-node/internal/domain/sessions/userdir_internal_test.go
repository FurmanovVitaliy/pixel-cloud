package sessions

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// brokenRunner runs no container.
type brokenRunner struct{}

func (brokenRunner) Run(context.Context, ContainerSpec) (string, error) {
	return "", errors.New("docker down")
}

func (brokenRunner) Output(context.Context, ContainerSpec) (string, error) {
	return "", errors.New("docker down")
}

func (brokenRunner) Wait(context.Context, string) error                       { return nil }
func (brokenRunner) WaitExit(context.Context, string) (int, error)            { return 0, nil }
func (brokenRunner) Stop(context.Context, string, time.Duration) error        { return nil }
func (brokenRunner) Remove(context.Context, string) error                     { return nil }
func (brokenRunner) RemoveByPrefix(context.Context, string) ([]string, error) { return nil, nil }

// sharing is a service with a game user of its own, in the station user's group.
func sharing(gid int) *Service {
	s := &Service{log: slog.New(slog.DiscardHandler), runner: brokenRunner{}}
	s.cfg.GameUID, s.cfg.GameGID = os.Getuid()+1, gid

	return s
}

// A container that does not run leaves the player's directory as it is: opening it is best
// effort, giving it to the game is an error.
func TestUserDirContainers_ADockerThatIsDown(t *testing.T) {
	t.Parallel()

	s := sharing(os.Getgid())
	s.openToStation(context.Background(), t.TempDir())
	require.Error(t, s.giveToGame(context.Background(), t.TempDir()))
}

// The player's directory is not made where its parent cannot be, nor in a folder the station
// cannot write; a link in its place is refused.
func TestMakeUserDir_Fails(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	s := sharing(os.Getgid())
	base := t.TempDir()

	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	require.Error(t, s.makeUserDir(filepath.Join(file, "users", "u")))

	readOnly := filepath.Join(base, "ro")
	require.NoError(t, os.Mkdir(readOnly, 0o500))
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o700) })
	require.Error(t, s.makeUserDir(filepath.Join(readOnly, "u")))

	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(t.TempDir(), link))
	require.Error(t, s.makeUserDir(link))

	require.Error(t, s.shareDir(filepath.Join(base, "none")))
	require.Error(t, s.shareWithGame(filepath.Join(base, "none")))
}

// Sharing passes over what is neither a directory nor a file, fails on a folder it cannot open
// or a group the station is not in, and stops at a tree too deep.
func TestShareWithGame_WhatItPassesAndWhereItStops(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root opens and gives anything")
	}

	root := t.TempDir()
	require.NoError(t, syscall.Mkfifo(filepath.Join(root, "pipe"), 0o600))
	require.NoError(t, sharing(os.Getgid()).shareWithGame(root))

	require.Error(t, sharing(0).shareWithGame(t.TempDir()), "root's group is not the station's")

	closed := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(closed, "c"), 0))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(closed, "c"), 0o700) })
	require.Error(t, sharing(os.Getgid()).shareWithGame(closed))

	budget := 0
	require.ErrorIs(t, sharing(os.Getgid()).shareTree(-1, 0, &budget), errTreeTooLarge)
	assert.ErrorIs(t, sharing(os.Getgid()).shareTree(-1, maxSharedDepth+1, new(int)), errTreeTooLarge)
}
