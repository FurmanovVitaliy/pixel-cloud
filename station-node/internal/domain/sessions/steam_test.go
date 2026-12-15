package sessions_test

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// In the steam mode the game runs through the player's Steam: the Steam library at its
// own path and writable instead of the game's folder, the app id instead of an executable, a
// network that reaches Steam, and the RTP through the session's sockets still. Steam is the
// session's copy of the station's client.
func TestCreateSession_SteamMode(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	steamDir := newSteamDir(t)
	runner.onOpener = copySteam
	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	svc, _, _ := newServiceWithTimeouts(t, 2, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
		c.Steam = sessions.SteamConfig{Network: "bridge", DNS: []string{"198.51.100.53", "198.51.100.54"}, Seccomp: "/etc/x/steam.json"}
		c.SteamDir = steamDir
	})
	svc.SetMode(mode.Steam)

	_, err = start(context.Background(), svc, sessions.CreateParams{SessionID: "session-1", Username: "alice", GameID: testSteamGameID})
	require.NoError(t, err)

	require.Len(t, runner.specs, 1)
	spec := runner.specs[0]
	assert.Equal(t, "pixel-cloud/session:test", spec.Image)
	assert.Equal(t, "bridge", spec.NetworkMode)
	// The station's own resolver is on its local network, closed to the session.
	assert.Equal(t, []string{"198.51.100.53", "198.51.100.54"}, spec.DNS)
	assert.Empty(t, spec.Caps)

	library := testSteamLibrary()

	assert.Equal(t, "steam", spec.Env["GAME_LAUNCHER"])
	assert.Equal(t, "620", spec.Env["STEAM_APP_ID"])
	assert.Equal(t, library, spec.Env["STEAM_LIBRARY"])
	// No cuse and no seat rule here, so the session does not get its own uinput.
	assert.NotContains(t, spec.Env, "PIXELCLOUD_STEAM_INPUT")
	assert.Empty(t, spec.DeviceRules)

	for _, device := range spec.Devices {
		assert.NotContains(t, device, "/dev/uinput")
	}

	assert.NotContains(t, spec.Env, "GAME_EXEC")
	assert.Equal(t, "/run/pixelcloud", spec.Env["RTP_SOCKET_DIR"])

	// Steam writes its own directory in the image and starts its runtime in namespaces of
	// its own: no read-only root, the namespaces unconfined; no privileges.
	assert.False(t, spec.Locked)
	assert.True(t, spec.Unprivileged, "no capability, none gained")
	assert.Equal(t, []string{"seccomp=/etc/x/steam.json", "apparmor=unconfined", "systempaths=unconfined"}, spec.SecurityOpts)
	assert.Equal(t, "1g", spec.ShmSize, "Steam's web helper needs more than docker's 64 MB")

	// The session's own copy of the station's client, made by the game's user without a network.
	session := filepath.Join(steamDir, "sessions", "session-1")

	// The session's library at the station's library's path, writable: Steam drops a library it
	// cannot write. In it only the game and Steam's tools, each over the station's copy with the
	// session's layer above; the station's library itself is not mounted.
	assert.Contains(t, spec.Mounts, sessions.Mount{Source: filepath.Join(session, "library"), Target: library})
	assert.NotContains(t, spec.Mounts, sessions.Mount{Source: library, Target: library})

	overlays := map[string]string{}

	for _, m := range spec.Mounts {
		if m.Overlay != nil {
			assert.Equal(t, m.Source, m.Target, "over the station's copy, at its path")
			assert.True(t, strings.HasPrefix(m.Overlay.Upper, filepath.Join(session, "overlay")), "the layer is the session's")
			overlays[filepath.Base(m.Source)] = m.Source
		}
	}

	assert.ElementsMatch(t, []string{"Portal 2", "Steamworks Shared", "620"}, mapsKeys(overlays), "the game, a tool, the game's shader cache")
	assert.Contains(t, spec.Mounts, sessions.Mount{
		Source: filepath.Join(session, "runtime", "SteamLinuxRuntime_sniper"),
		Target: filepath.Join(library, "steamapps", "common", "SteamLinuxRuntime_sniper"),
	}, "a runtime is the session's copy")

	manifests, err := filepath.Glob(filepath.Join(session, "library", "steamapps", "appmanifest_*.acf"))
	require.NoError(t, err)

	names := make([]string, 0, len(manifests))
	for _, m := range manifests {
		names = append(names, filepath.Base(m))
	}

	assert.ElementsMatch(t, []string{"appmanifest_620.acf", "appmanifest_1628350.acf", "appmanifest_228980.acf"}, names, "no other game")
	assert.FileExists(t, filepath.Join(session, "library", "libraryfolder.vdf"))
	assert.NoDirExists(t, filepath.Join(session, "library", "steamapps", "common", "Other Game"))
	assert.Contains(t, spec.Mounts, sessions.Mount{Source: filepath.Join(session, "client"), Target: "/opt/steam"})
	copier := steamCopier(t, runner)
	assert.True(t, copier.Locked)
	assert.Equal(t, sessions.NetworkNone, copier.NetworkMode)
	assert.Contains(t, copier.Mounts, sessions.Mount{Source: filepath.Join(steamDir, "client", "1"), Target: "/ref", ReadOnly: true})

	// A game the scanner did not find in a Steam library does not start in the steam mode.
	_, err = start(context.Background(), svc, sessions.CreateParams{SessionID: "session-2", Username: "bob", GameID: testGameID})
	require.ErrorIs(t, err, sessions.ErrGameNotFound)

	// The copy goes with the session.
	require.NoError(t, svc.StopSession(context.Background(), "session-1"))
	assert.Eventually(t, func() bool {
		_, statErr := os.Stat(session)
		return os.IsNotExist(statErr)
	}, 5*time.Second, 10*time.Millisecond)
}

// Without the station's client the steam mode cannot start a game, and the station asks for it.
func TestCreateSession_SteamModeWithoutClient(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	svc, _, _ := newServiceWithTimeouts(t, 2, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
		c.Steam = sessions.SteamConfig{Network: "bridge"}
		c.SteamDir = t.TempDir()
	})
	svc.SetMode(mode.Steam)

	_, err = start(context.Background(), svc, sessions.CreateParams{SessionID: "session-1", Username: "alice", GameID: testSteamGameID})
	require.ErrorIs(t, err, sessions.ErrContainerStart)
	assert.Empty(t, runner.specs, "no game container without Steam")
}

// newSteamDir is a station's Steam directory with a client, version 1.
func newSteamDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "client", "1"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "client", "1", "steam.sh"), []byte("#!/bin/sh\n"), 0o755))
	require.NoError(t, os.Symlink("1", filepath.Join(dir, "client", "current")))

	return dir
}

// copySteam does what steam-copy.sh does to finish: the mark the station waits for.
func copySteam(spec sessions.ContainerSpec) {
	if spec.Entrypoint != "/opt/pixel-cloud/steam-copy.sh" {
		return
	}

	for _, m := range spec.Mounts {
		if m.Target == "/session" {
			_ = os.WriteFile(filepath.Join(m.Source, ".copied"), nil, 0o600)
		}
	}
}

func steamCopier(t *testing.T, runner *fakeRunner) sessions.ContainerSpec {
	t.Helper()

	runner.mu.Lock()
	defer runner.mu.Unlock()

	for i := range runner.openers {
		if runner.openers[i].Entrypoint == "/opt/pixel-cloud/steam-copy.sh" {
			return runner.openers[i]
		}
	}

	t.Fatal("no steam-copy.sh container")

	return sessions.ContainerSpec{}
}

func mapsKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// steamWithKeys is a steam mode service whose sessions the player's keys channel starts.
func steamWithKeys(t *testing.T) (*sessions.Service, string, *fakeStreamer, *fakeRunner) {
	t.Helper()
	resources, runner := newFakeResources(t), newFakeRunner()
	runner.onOpener = copySteam
	steamDir := newSteamDir(t)
	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	svc, usersDir, streamer := newServiceWithTimeouts(t, 2, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
		c.Steam = sessions.SteamConfig{Network: "bridge"}
		c.SteamDir = steamDir
	})
	svc.SetMode(mode.Steam)
	svc.SetSignInEvery(10 * time.Millisecond)

	return svc, usersDir, streamer, runner
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// startSteam creates a steam session of the user and gives it the keys message.
func startSteam(t *testing.T, svc *sessions.Service, streamer *fakeStreamer, id, user, extra string) *keysChannel {
	t.Helper()

	_, err := svc.CreateSession(context.Background(), sessions.CreateParams{SessionID: id, Username: user, GameID: testSteamGameID})
	require.NoError(t, err)

	ch := openKeys(t, svc, streamer, id)
	assert.Equal(t, true, ch.last()["steam"], "the browser hears the session runs Steam")

	streamer.params(id).OnKeys([]byte(`{"old_version":0,"new_key":"` + dataKey('n') + `","new_version":1` + extra + `}`))
	require.Eventually(t, func() bool { return ch.last()["state"] == "running" }, 5*time.Second, 5*time.Millisecond)

	return ch
}

func specOf(runner *fakeRunner, id string) sessions.ContainerSpec {
	runner.mu.Lock()
	defer runner.mu.Unlock()

	for i := range runner.specs {
		if runner.specs[i].Name == "pixel-cloud-session-"+id {
			return runner.specs[i]
		}
	}

	return sessions.ContainerSpec{}
}

// A trusted station gets the player's Steam sign-in and gives back what Steam renews; one from a
// copy of the player's data from before goes to the browser too.
func TestSteamSignIn_OnATrustedStation(t *testing.T) {
	t.Parallel()
	svc, usersDir, streamer, runner := steamWithKeys(t)

	ch := startSteam(t, svc, streamer, "session-1", "alice",
		`,"trusted":true,"steam_sign_in":{"local.vdf":"`+b64("token")+`","config/loginusers.vdf":"`+b64("users")+`"}`)

	own := filepath.Join(usersDir, "alice", "steam")
	assert.Equal(t, "token", read(t, filepath.Join(own, "local.vdf")))
	assert.Equal(t, "users", read(t, filepath.Join(own, "config", "loginusers.vdf")))
	assert.NotContains(t, specOf(runner, "session-1").Env, "STEAM_SIGN_OUT")

	time.Sleep(50 * time.Millisecond)
	assert.Empty(t, ch.sentSignIns(), "the browser has this one")

	require.NoError(t, os.WriteFile(filepath.Join(own, "local.vdf"), []byte("renewed"), 0o600))
	require.Eventually(t, func() bool { return len(ch.sentSignIns()) == 1 }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, map[string]string{"local.vdf": b64("renewed"), "config/loginusers.vdf": b64("users")}, ch.sentSignIns()[0])

	time.Sleep(50 * time.Millisecond)
	assert.Len(t, ch.sentSignIns(), 1, "once for each sign-in")

	// Steam writes the list of accounts seconds after local.vdf: that goes to the browser too.
	require.NoError(t, os.WriteFile(filepath.Join(own, "config", "loginusers.vdf"), []byte("users and alice"), 0o600))
	require.Eventually(t, func() bool { return len(ch.sentSignIns()) == 2 }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, b64("users and alice"), ch.sentSignIns()[1]["config/loginusers.vdf"])

	// The player's data from an older station holds the sign-in, and the browser has none yet.
	write(t, filepath.Join(usersDir, "bob", "steam", "local.vdf"), "from the copy")

	bob := startSteam(t, svc, streamer, "session-2", "bob", `,"trusted":true`)
	require.Eventually(t, func() bool { return len(bob.sentSignIns()) == 1 }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, b64("from the copy"), bob.sentSignIns()[0]["local.vdf"])
}

// Any other station plays without the sign-in: one from before is taken out, Steam signs out at
// the end, and nothing of a sign-in goes to the browser.
func TestSteamSignIn_OnAStationNotTrusted(t *testing.T) {
	t.Parallel()
	svc, usersDir, streamer, runner := steamWithKeys(t)
	own := filepath.Join(usersDir, "alice", "steam")
	write(t, filepath.Join(own, "local.vdf"), "from the copy")
	write(t, filepath.Join(own, "config", "config.vdf"), "config")
	write(t, filepath.Join(own, "userdata", "1", "config", "localconfig.vdf"), "settings")

	ch := startSteam(t, svc, streamer, "session-1", "alice", `,"steam_sign_in":{"local.vdf":"`+b64("token")+`"}`)

	assert.NoFileExists(t, filepath.Join(own, "local.vdf"))
	assert.NoFileExists(t, filepath.Join(own, "config", "config.vdf"))
	assert.FileExists(t, filepath.Join(own, "userdata", "1", "config", "localconfig.vdf"), "the player's settings stay")
	assert.Equal(t, "1", specOf(runner, "session-1").Env["STEAM_SIGN_OUT"])

	write(t, filepath.Join(own, "local.vdf"), "signed in by QR")
	time.Sleep(100 * time.Millisecond)
	assert.Empty(t, ch.sentSignIns())
}

func write(t *testing.T, path, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
}

func read(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data)
}

// The update of the station's Steam client resolves through the same servers as a session: the
// station's own resolver is on its local network, closed to both.
func TestSteamUpdate_UsesTheSessionsDNS(t *testing.T) {
	t.Parallel()

	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 2, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.Steam = sessions.SteamConfig{Network: "pixel-cloud-session", DNS: []string{"198.51.100.53", "198.51.100.54"}, Seccomp: "/etc/x/steam.json"}
		c.SteamDir = t.TempDir()
	})

	_ = svc.RunSteamUpdate(context.Background())

	runner.mu.Lock()
	defer runner.mu.Unlock()

	var update *sessions.ContainerSpec

	for i := range runner.openers {
		if strings.HasPrefix(runner.openers[i].Name, "pixel-cloud-steam-update-") {
			update = &runner.openers[i]
		}
	}

	require.NotNil(t, update)
	assert.Equal(t, "pixel-cloud-session", update.NetworkMode)
	assert.Equal(t, []string{"198.51.100.53", "198.51.100.54"}, update.DNS)
	assert.True(t, update.Unprivileged, "no capability, none gained")
	assert.Contains(t, update.SecurityOpts, "seccomp=/etc/x/steam.json")
}
