package sessions_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// steamService is a steam mode service whose game runs as a user of its own, in the station
// user's group, with its Steam in steamDir.
func steamService(t *testing.T, steamDir string, runner *fakeRunner) (*sessions.Service, *fakeStreamer) {
	t.Helper()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })

	svc, _, streamer := newServiceWithTimeouts(t, 2, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
		c.Steam = sessions.SteamConfig{Network: "bridge"}
		c.SteamDir = steamDir
		c.GameUID, c.GameGID = os.Getuid()+1, os.Getgid()
	})
	svc.SetMode(mode.Steam)

	return svc, streamer
}

// With a game user of its own a steam session's copies are shared with the game's group, and the
// game's user empties them when the session ends; a container that fails to empty them is logged.
func TestSteamSession_AGameUserOfItsOwn(t *testing.T) {
	t.Parallel()

	steamDir, runner := newSteamDir(t), newFakeRunner()
	runner.onOpener = copySteam
	svc, streamer := steamService(t, steamDir, runner)

	startSteam(t, svc, streamer, "s1", "alice", "")
	require.NoError(t, svc.StopSession(context.Background(), "s1"))
	assert.NoDirExists(t, filepath.Join(steamDir, "sessions", "s1"))

	startSteam(t, svc, streamer, "s2", "bob", "")
	runner.set(func(r *fakeRunner) { r.runErr = errors.New("docker down") })
	require.NoError(t, svc.StopSession(context.Background(), "s2"))
	assert.NoDirExists(t, filepath.Join(steamDir, "sessions", "s2"), "the station removes its own")
}

// A copy of the client that does not finish fails the session and leaves nothing of it.
func TestSteamSession_ACopyThatDoesNotFinish(t *testing.T) {
	t.Parallel()

	steamDir := newSteamDir(t)
	svc, _ := steamService(t, steamDir, newFakeRunner())

	_, err := svc.CreateSession(context.Background(), sessions.CreateParams{SessionID: "s1", Username: "alice", GameID: testSteamGameID})
	require.Error(t, err)
	assert.NoDirExists(t, filepath.Join(steamDir, "sessions", "s1"))
}

// A starting station removes the Steam copies of the sessions a stopped one left.
func TestSteamSession_LeftoversAreRemovedAtTheStart(t *testing.T) {
	t.Parallel()

	steamDir := newSteamDir(t)
	require.NoError(t, os.MkdirAll(filepath.Join(steamDir, "sessions", "old", "client"), 0o755))

	steamService(t, steamDir, newFakeRunner())
	assert.NoDirExists(t, filepath.Join(steamDir, "sessions", "old"))
}

// A sign-in that cannot be placed in the player's directory fails the start; one Steam keeps that
// cannot be read while the game runs is logged and looked at again, until the session ends.
func TestSteamSession_ASignInThatCannotBePlacedOrRead(t *testing.T) {
	t.Parallel()

	svc, usersDir, streamer, _ := steamWithKeys(t)
	signIn := `,"trusted":true,"steam_sign_in":{"local.vdf":"` + b64("token") + `"}`

	require.NoError(t, os.MkdirAll(filepath.Join(usersDir, "bob"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(usersDir, "bob", "steam"), nil, 0o600))

	_, err := svc.CreateSession(context.Background(), sessions.CreateParams{SessionID: "s2", Username: "bob", GameID: testSteamGameID})
	require.NoError(t, err)

	ch := openKeys(t, svc, streamer, "s2")
	streamer.params("s2").OnKeys([]byte(`{"old_version":0,"new_key":"` + dataKey('n') + `","new_version":1` + signIn + `}`))
	require.Eventually(t, func() bool { return ch.last()["state"] == "failed" }, 5*time.Second, 5*time.Millisecond)

	alice := startSteam(t, svc, streamer, "s1", "alice", signIn)
	local := filepath.Join(usersDir, "alice", "steam", "local.vdf")
	require.NoError(t, os.Remove(local))
	require.NoError(t, os.Mkdir(local, 0o700))

	time.Sleep(50 * time.Millisecond) // a few looks
	assert.Empty(t, alice.sentSignIns())

	// The looks end with the session, while the station runs on.
	require.NoError(t, svc.StopSession(context.Background(), "s1"))
	time.Sleep(30 * time.Millisecond)
}
