package sessions_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// updateSteam does what steam-update.sh does to finish, and then what after, when set.
func updateSteam(after func(client string)) func(sessions.ContainerSpec) {
	return func(spec sessions.ContainerSpec) {
		if spec.Entrypoint != "/opt/pixel-cloud/steam-update.sh" {
			return
		}

		for _, m := range spec.Mounts {
			if m.Target == "/client" {
				_ = os.WriteFile(filepath.Join(m.Source, ".pixelcloud-updated"), nil, 0o600)

				if after != nil {
					after(filepath.Dir(m.Source))
				}
			}
		}
	}
}

// steamUpdater is a service whose Steam client lives in steamDir.
func steamUpdater(t *testing.T, steamDir string, onOpener func(sessions.ContainerSpec)) *sessions.Service {
	t.Helper()

	runner := newFakeRunner()
	runner.onOpener = onOpener
	svc, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.SteamDir = steamDir
	})

	return svc
}

func current(t *testing.T, steamDir string) string {
	t.Helper()

	target, err := os.Readlink(filepath.Join(steamDir, "client", "current"))
	require.NoError(t, err)

	return target
}

// An update makes a version from nothing, or copies the current one, and makes it current. Of the older versions only the last stays, which a session may still copy.
func TestSteamUpdate_MakesAVersionCurrent(t *testing.T) {
	t.Parallel()

	steamDir := t.TempDir()
	for _, old := range []string{"100", "200", "notes"} {
		require.NoError(t, os.MkdirAll(filepath.Join(steamDir, "client", old), 0o755))
	}

	svc := steamUpdater(t, steamDir, updateSteam(nil))
	require.NoError(t, svc.RunSteamUpdate(context.Background()))

	first := current(t, steamDir)
	assert.FileExists(t, filepath.Join(steamDir, "client", first, ".pixelcloud-updated"))
	assert.NoDirExists(t, filepath.Join(steamDir, "client", "100"))
	assert.DirExists(t, filepath.Join(steamDir, "client", "200"))
	assert.DirExists(t, filepath.Join(steamDir, "client", "notes"))

	copied := newSteamDir(t) // current is version 1, with steam.sh
	require.NoError(t, steamUpdater(t, copied, updateSteam(nil)).RunSteamUpdate(context.Background()))
	assert.NotEqual(t, "1", current(t, copied))
	assert.FileExists(t, filepath.Join(copied, "client", current(t, copied), "steam.sh"), "copied from the current one")
}

// The station in steam mode updates its client at once.
func TestSteamUpdate_OnTheSteamMode(t *testing.T) {
	t.Parallel()

	steamDir := t.TempDir()
	svc := steamUpdater(t, steamDir, updateSteam(nil))
	svc.SetMode(mode.Steam)

	require.Eventually(t, func() bool {
		_, err := os.Readlink(filepath.Join(steamDir, "client", "current"))
		return err == nil
	}, 5*time.Second, 10*time.Millisecond)
}

// An update fails where the client's folder cannot be made or written, where the current client
// does not copy, and where the new version cannot be made current.
func TestSteamUpdate_Fails(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	require.Error(t, steamUpdater(t, file, updateSteam(nil)).RunSteamUpdate(context.Background()), "the folder")

	readOnly := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(readOnly, "client"), 0o500))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(readOnly, "client"), 0o700) })
	require.Error(t, steamUpdater(t, readOnly, updateSteam(nil)).RunSteamUpdate(context.Background()), "a version")

	gone := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(gone, "client"), 0o755))
	require.NoError(t, os.Symlink("9", filepath.Join(gone, "client", "current")))
	require.Error(t, steamUpdater(t, gone, updateSteam(nil)).RunSteamUpdate(context.Background()), "the copy")

	locked := t.TempDir()
	lock := updateSteam(func(client string) { _ = os.Chmod(client, 0o500) })

	t.Cleanup(func() { _ = os.Chmod(filepath.Join(locked, "client"), 0o700) })
	require.Error(t, steamUpdater(t, locked, lock).RunSteamUpdate(context.Background()), "the link")

	taken := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(taken, "client", "current", "x"), 0o755))
	require.Error(t, steamUpdater(t, taken, updateSteam(nil)).RunSteamUpdate(context.Background()), "current is a folder")
}
