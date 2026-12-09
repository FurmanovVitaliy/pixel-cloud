package sessions

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tempSteamInput publishes a session's nodes under root; what it fails is set.
type tempSteamInput struct {
	root                string
	ready, dir, started error
	invalid             bool
	stopped             *int
}

func (f tempSteamInput) Ready() error                { return f.ready }
func (f tempSteamInput) DirReady() error             { return f.dir }
func (f tempSteamInput) ValidID(string) bool         { return !f.invalid }
func (f tempSteamInput) Dir(sessionID string) string { return filepath.Join(f.root, sessionID) }
func (f tempSteamInput) Start(string) (string, func(), error) {
	if f.started != nil {
		return "", nil, f.started
	}

	return "/dev/null", func() { *f.stopped++ }, nil
}

func steamInputService(driver SteamInput, gid int) *Service {
	s := &Service{log: slog.New(slog.DiscardHandler), ctx: context.Background(), steamInput: driver}
	if gid >= 0 {
		s.cfg.GameUID, s.cfg.GameGID = os.Getuid()+1, gid
	}

	return s
}

// A session gets its own uinput: the node, the folder its pads appear in over the game's input
// folder, the station's pad on top; stopping it ends the uinput and removes the folder.
func TestOpenSteamInput(t *testing.T) {
	t.Parallel()

	stopped := 0
	driver := tempSteamInput{root: t.TempDir(), stopped: &stopped}

	for _, gid := range []int{-1, os.Getgid()} {
		spec := ContainerSpec{Env: map[string]string{}}
		stop := steamInputService(driver, gid).attachSteamInput(context.Background(), "s1", "/dev/input/event7", &spec)
		require.NotNil(t, stop)

		assert.Equal(t, []string{"/dev/null:/dev/uinput"}, spec.Devices)
		assert.Equal(t, "1", spec.Env["PIXELCLOUD_STEAM_INPUT"])
		assert.Contains(t, spec.Mounts, Mount{Source: filepath.Join(driver.root, "s1"), Target: containerInputDir})
		assert.DirExists(t, filepath.Join(driver.root, "s1"))

		sessionDevices{steamInput: stop}.close()
		assert.NoDirExists(t, filepath.Join(driver.root, "s1"))
	}

	assert.Equal(t, 2, stopped)
}

// Steam Input stays off where the PC cannot isolate it, the session's id is bad, the folder for
// its nodes cannot be made or given to the game's group, or the uinput does not start.
func TestOpenSteamInput_Off(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	stopped := 0
	root := t.TempDir()

	stuck := filepath.Join(t.TempDir(), "stuck")
	require.NoError(t, os.MkdirAll(filepath.Join(stuck, "s1", "locked", "x"), 0o750))
	require.NoError(t, os.Chmod(filepath.Join(stuck, "s1", "locked"), 0o500))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(stuck, "s1", "locked"), 0o750) })

	for name, c := range map[string]struct {
		driver SteamInput
		gid    int
	}{
		"no driver":        {nil, -1},
		"not ready":        {tempSteamInput{root: root, ready: errors.New("no seat rule")}, -1},
		"bad id":           {tempSteamInput{root: root, invalid: true}, -1},
		"folder not ready": {tempSteamInput{root: root, dir: errors.New("no udev rule")}, -1},
		"a leftover":       {tempSteamInput{root: stuck}, -1},
		"no root":          {tempSteamInput{root: filepath.Join(root, "none")}, -1},
		"root's group":     {tempSteamInput{root: root}, 0},
		"no uinput":        {tempSteamInput{root: root, started: errors.New("busy"), stopped: &stopped}, -1},
	} {
		spec := ContainerSpec{Env: map[string]string{}}
		assert.Nil(t, steamInputService(c.driver, c.gid).attachSteamInput(context.Background(), "s1", "/dev/input/event7", &spec), name)
		assert.Empty(t, spec.Devices, name)
	}

	assert.NoDirExists(t, filepath.Join(root, "s1"), "nothing of a session that got none stays")
}

// A folder of pads that cannot be removed when the session ends is logged.
func TestOpenSteamInput_AFolderThatStays(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root removes anything")
	}

	stopped := 0
	driver := tempSteamInput{root: t.TempDir(), stopped: &stopped}
	spec := ContainerSpec{Env: map[string]string{}}
	stop := steamInputService(driver, -1).attachSteamInput(context.Background(), "s1", "/dev/input/event7", &spec)
	require.NotNil(t, stop)

	locked := filepath.Join(driver.root, "s1", "locked")
	require.NoError(t, os.MkdirAll(filepath.Join(locked, "x"), 0o750))
	require.NoError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o750) })

	stop()
	assert.Equal(t, 1, stopped)
}
