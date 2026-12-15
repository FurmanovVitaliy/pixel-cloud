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

// The station's shader cache outlives the session: it is mounted in the player's ~/.cache, Mesa
// is pointed at it, and the mountpoint is the station's, not docker's root-owned one.
func TestCreateSession_StationShaderCache(t *testing.T) {
	t.Parallel()

	cache := filepath.Join(t.TempDir(), "shader-cache")
	runner := newFakeRunner()
	svc, usersDir, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.ShaderCacheDir = cache
	})

	_, err := start(context.Background(), svc, createParams("s1", "alice"))
	require.NoError(t, err)

	spec := specOf(runner, "s1")
	assert.Contains(t, spec.Mounts, sessions.Mount{Source: cache, Target: "/home/player/.cache/pixel-cloud-shaders"})
	assert.Equal(t, "/home/player/.cache/pixel-cloud-shaders", spec.Env["MESA_SHADER_CACHE_DIR"])
	assert.Equal(t, "10G", spec.Env["MESA_SHADER_CACHE_MAX_SIZE"])
	// Not a Steam app: no vkd3d-proton folder to give.
	assert.NotContains(t, spec.Env, "VKD3D_SHADER_CACHE_PATH")

	assert.DirExists(t, cache)
	assert.DirExists(t, filepath.Join(usersDir, "alice", ".cache", "pixel-cloud-shaders"))
}

// A Steam app's vkd3d-proton cache is in the station's too, in a folder of the app's own: in the
// game's folder it is gone with the session's overlay.
func TestCreateSession_StationVkd3dCache(t *testing.T) {
	t.Parallel()

	cache := filepath.Join(t.TempDir(), "shader-cache")
	runner := newFakeRunner()
	runner.onOpener = copySteam
	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	svc, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
		c.Steam = sessions.SteamConfig{Network: "bridge"}
		c.SteamDir = newSteamDir(t)
		c.ShaderCacheDir = cache
	})
	svc.SetMode(mode.Steam)

	_, err = start(context.Background(), svc, sessions.CreateParams{SessionID: "s1", Username: "alice", GameID: testSteamGameID})
	require.NoError(t, err)

	spec := specOf(runner, "s1")
	assert.Equal(t, "/home/player/.cache/pixel-cloud-shaders/vkd3d/620", spec.Env["VKD3D_SHADER_CACHE_PATH"])
	assert.Equal(t, "/home/player/.cache/pixel-cloud-shaders", spec.Env["MESA_SHADER_CACHE_DIR"])
	assert.DirExists(t, filepath.Join(cache, "vkd3d", "620"))
}

// Without the directory the session keeps Mesa's own cache, and a station's cache that cannot be
// made fails the session.
func TestCreateSession_NoStationShaderCache(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour)

	_, err := start(context.Background(), svc, createParams("s1", "alice"))
	require.NoError(t, err)
	assert.NotContains(t, specOf(runner, "s1").Env, "MESA_SHADER_CACHE_DIR")

	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	broken, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), newFakeRunner(), time.Hour, time.Hour, func(c *sessions.Config) {
		c.ShaderCacheDir = filepath.Join(file, "shader-cache")
	})

	_, err = broken.CreateSession(context.Background(), createParams("s2", "bob"))
	require.ErrorIs(t, err, sessions.ErrResourcesNotUsable)
}

// A vkd3d-proton folder that cannot be made fails the session, and so does a player's directory
// where the cache's mountpoint cannot be made.
func TestCreateSession_ShaderCacheFoldersNotMade(t *testing.T) {
	t.Parallel()

	cache := filepath.Join(t.TempDir(), "shader-cache")
	require.NoError(t, os.MkdirAll(cache, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(cache, "vkd3d"), nil, 0o600))

	runner := newFakeRunner()
	runner.onOpener = copySteam
	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	svc, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
		c.Steam = sessions.SteamConfig{Network: "bridge"}
		c.SteamDir = newSteamDir(t)
		c.ShaderCacheDir = cache
	})
	svc.SetMode(mode.Steam)

	_, err = svc.CreateSession(context.Background(), sessions.CreateParams{SessionID: "s1", Username: "alice", GameID: testSteamGameID})
	require.Error(t, err)

	other, usersDir, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), newFakeRunner(), time.Hour, time.Hour, func(c *sessions.Config) {
		c.ShaderCacheDir = filepath.Join(t.TempDir(), "shader-cache")
	})
	require.NoError(t, os.MkdirAll(filepath.Join(usersDir, "bob"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(usersDir, "bob", ".cache"), nil, 0o600))

	_, err = start(context.Background(), other, createParams("s2", "bob"))
	require.ErrorIs(t, err, sessions.ErrUserDirFailed)
}
