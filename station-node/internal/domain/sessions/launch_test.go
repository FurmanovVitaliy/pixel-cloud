package sessions_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	playerData "github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keysChannel is the station's side of a player's keys channel: what the station said on it, the
// states and the Steam sign-ins apart.
type keysChannel struct {
	mu      sync.Mutex
	states  []map[string]any
	signIns []map[string]string
}

func (c *keysChannel) send(data []byte) error {
	var state map[string]any
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if signIn, ok := state["steam_sign_in"].(map[string]any); ok {
		files := map[string]string{}
		for name, v := range signIn {
			files[name], _ = v.(string)
		}

		c.signIns = append(c.signIns, files)

		return nil
	}

	c.states = append(c.states, state)

	return nil
}

func (c *keysChannel) sentSignIns() []map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]map[string]string(nil), c.signIns...)
}

func (c *keysChannel) said() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	var out []string

	for _, s := range c.states {
		state, _ := s["state"].(string)
		out = append(out, state)
	}

	return out
}

func (c *keysChannel) last() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.states) == 0 {
		return nil
	}

	return c.states[len(c.states)-1]
}

func dataKey(b byte) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(rune(b)), 32)))
}

// openKeys streams the session, brings the player's connection up and opens its keys channel.
func openKeys(t *testing.T, svc *sessions.Service, streamer *fakeStreamer, sessionID string) *keysChannel {
	t.Helper()
	require.NoError(t, svc.StartStreaming(context.Background(), sessionID, discardSink{}))
	streamer.connect(sessionID)

	ch := &keysChannel{}
	streamer.params(sessionID).OnKeysOpen(ch.send)

	return ch
}

// A created session holds its slot and waits for the player's keys: no data is restored and no
// container runs before the browser gives them.
func TestCreateSession_WaitsForThePlayersKeys(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 1, resources, runner)
	saves := &fakeSaves{runner: runner}
	svc.WithSaves(saves)

	created, err := svc.CreateSession(context.Background(), createParams("session-1", "alice"))
	require.NoError(t, err)
	assert.Equal(t, sessions.StatusWaiting, created.Status)
	assert.Empty(t, created.ContainerID)
	assert.Equal(t, 0, svc.AvailableSlots())
	assert.Empty(t, runner.specs)

	ch := openKeys(t, svc, streamer, "session-1")
	assert.Equal(t, []string{"waiting"}, ch.said())

	streamer.params("session-1").OnKeys([]byte(`{"old_key":"` + dataKey('o') + `","old_version":3,"new_key":"` + dataKey('n') + `","new_version":4}`))
	require.Eventually(t, func() bool { return len(ch.said()) == 3 }, time.Second, 5*time.Millisecond)
	assert.Equal(t, []string{"waiting", "starting", "running"}, ch.said())

	runner.mu.Lock()
	assert.Len(t, runner.specs, 1)
	runner.mu.Unlock()
	saves.mu.Lock()
	require.Len(t, saves.keys, 1)
	assert.Equal(t, uint64(3), saves.keys[0].OldVersion)
	assert.Equal(t, uint64(4), saves.keys[0].NewVersion)
	saves.mu.Unlock()

	// A reconnect finds the game running and gives no keys again.
	ch = openKeys(t, svc, streamer, "session-1")
	assert.Equal(t, []string{"running"}, ch.said())
	streamer.params("session-1").OnKeys([]byte(`{"clean":true}`))
	require.Eventually(t, func() bool { return len(ch.said()) == 2 }, time.Second, 5*time.Millisecond)
	assert.Equal(t, "running", ch.last()["state"])

	runner.mu.Lock()
	assert.Len(t, runner.specs, 1, "one container")
	runner.mu.Unlock()
}

// A session that never started gives back its slot without any container to stop, and none of
// the player's data goes to the hub.
func TestStopSession_OfAWaitingSession(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)
	saves := &fakeSaves{runner: runner}
	svc.WithSaves(saves)

	_, err := svc.CreateSession(context.Background(), createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StopSession(context.Background(), "session-1"))

	assert.Equal(t, 1, svc.AvailableSlots())
	assert.Equal(t, 0, resources.heldBy("alice"))
	assert.Empty(t, runner.stopped)
	assert.Equal(t, []string{"hold alice", "let alice"}, saves.got())
}

// A station the browser did not trust plays a clean profile of the session's own: the player's
// data is neither fetched nor sent, and the profile goes with the session.
func TestLaunch_CleanProfile(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, usersDir, streamer := newServiceWithStreamer(t, 1, resources, runner)
	saves := &fakeSaves{runner: runner}
	svc.WithSaves(saves)
	require.NoError(t, os.MkdirAll(filepath.Join(usersDir, "alice"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(usersDir, "alice", "save"), []byte("level 5"), 0o600))

	_, err := svc.CreateSession(context.Background(), createParams("session-1", "alice"))
	require.NoError(t, err)

	ch := openKeys(t, svc, streamer, "session-1")
	streamer.params("session-1").OnKeys([]byte(`{"clean":true}`))
	require.Eventually(t, func() bool { return ch.last()["state"] == "running" }, time.Second, 5*time.Millisecond)

	clean := filepath.Join(usersDir, ".clean-session-1")

	runner.mu.Lock()
	assert.Equal(t, clean, runner.specs[0].Mounts[0].Source)
	runner.mu.Unlock()
	assert.DirExists(t, clean)

	require.NoError(t, svc.PauseSession(context.Background(), "session-1"))
	require.NoError(t, svc.StopSession(context.Background(), "session-1"))
	assert.NoDirExists(t, clean)
	assert.FileExists(t, filepath.Join(usersDir, "alice", "save"), "the player's own directory is not touched")
	assert.Equal(t, []string{"hold alice", "let alice"}, saves.got())
}

// A start that fails tells the browser why and gives the slot back.
func TestLaunch_FailureIsTold(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 1, resources, runner)
	svc.WithSaves(&fakeSaves{runner: runner, restoreErr: errors.New("the hub is away")})

	_, err := svc.CreateSession(context.Background(), createParams("session-1", "alice"))
	require.NoError(t, err)

	ch := openKeys(t, svc, streamer, "session-1")
	streamer.params("session-1").OnKeys([]byte(`{"old_key":"","old_version":0,"new_key":"` + dataKey('n') + `","new_version":1}`))
	require.Eventually(t, sessionsGone(svc), time.Second, 5*time.Millisecond)

	assert.Equal(t, map[string]any{"state": "failed", "reason": "the server could not get your saved games"}, ch.last())
	assert.Equal(t, 1, svc.AvailableSlots())
	assert.Equal(t, 0, resources.heldBy("alice"))
}

// A copy from the hub that the browser's key does not open fails the start even with a copy of
// the station's own: falling back would hide a substituted or rolled back copy.
func TestLaunch_CopyThatDoesNotOpenNeverFallsBack(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)
	svc.WithSaves(&fakeSaves{runner: runner, restoreErr: playerData.ErrOtherCopy, hasCopy: true})

	_, err := svc.CreateSession(context.Background(), createParams("session-1", "alice"))
	require.NoError(t, err)

	_, err = svc.Launch(context.Background(), "session-1", &playerData.Keys{New: make([]byte, 32), NewVersion: 2}, sessions.SteamSignIn{})
	require.ErrorIs(t, err, playerData.ErrOtherCopy)
	assert.Empty(t, runner.specs)
	assert.Equal(t, 1, svc.AvailableSlots())
}

// Keys the station cannot use start nothing.
func TestLaunch_BadKeysAreIgnored(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 1, resources, runner)

	_, err := svc.CreateSession(context.Background(), createParams("session-1", "alice"))
	require.NoError(t, err)

	ch := openKeys(t, svc, streamer, "session-1")
	streamer.params("session-1").OnKeys([]byte(`{"new_key":"short","new_version":1}`))
	time.Sleep(50 * time.Millisecond)

	assert.Equal(t, []string{"waiting"}, ch.said())
	assert.Equal(t, sessions.StatusWaiting, svc.List()[0].Status)
}

// A browser that connects and gives no keys holds the session no longer than a player who left.
func TestLaunch_ConnectedPlayerWithoutKeysTimesOut(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 50*time.Millisecond)

	_, err := svc.CreateSession(context.Background(), createParams("session-1", "alice"))
	require.NoError(t, err)
	openKeys(t, svc, streamer, "session-1")

	require.Eventually(t, sessionsGone(svc), 2*time.Second, 5*time.Millisecond)
	assert.Empty(t, runner.stopped, "no container ever ran")
}

// A stop that comes while the start runs waits for it and removes what it started.
func TestStopSession_DuringTheStart(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)
	saves := &fakeSaves{runner: runner, gate: make(chan struct{})}
	svc.WithSaves(saves)

	_, err := svc.CreateSession(context.Background(), createParams("session-1", "alice"))
	require.NoError(t, err)

	launched := make(chan error, 1)
	go func() {
		_, launchErr := svc.Launch(context.Background(), "session-1", &playerData.Keys{New: make([]byte, 32), NewVersion: 1}, sessions.SteamSignIn{})
		launched <- launchErr
	}()

	require.Eventually(t, func() bool { return svc.List()[0].Status == sessions.StatusStarting }, time.Second, 5*time.Millisecond)

	stopped := make(chan error, 1)
	go func() { stopped <- svc.StopSession(context.Background(), "session-1") }()

	select {
	case <-stopped:
		t.Fatal("the stop did not wait for the start")
	case <-time.After(50 * time.Millisecond):
	}

	close(saves.gate)
	require.NoError(t, <-stopped)
	require.ErrorIs(t, <-launched, sessions.ErrSessionStopping)

	assert.Equal(t, 1, svc.AvailableSlots())
	assert.Equal(t, 0, resources.heldBy("alice"))

	runner.mu.Lock()
	defer runner.mu.Unlock()

	assert.Len(t, runner.specs, 1)
	assert.Contains(t, runner.stopped, "container-pixel-cloud-session-session-1", "the container the start made is stopped")
}

func TestParseKeys(t *testing.T) {
	t.Parallel()

	keys, in, err := sessions.ParseKeys([]byte(`{"old_key":"` + dataKey('o') + `","old_version":3,"new_key":"` + dataKey('n') + `","new_version":4}`))
	require.NoError(t, err)
	assert.False(t, in.Trusted, "a station is not trusted unless the browser says so")
	assert.Equal(t, uint64(3), keys.OldVersion)
	assert.Len(t, keys.Old, 32)
	assert.Equal(t, uint64(4), keys.NewVersion)

	keys, _, err = sessions.ParseKeys([]byte(`{"old_version":0,"new_key":"` + dataKey('n') + `","new_version":1}`))
	require.NoError(t, err)
	assert.Nil(t, keys.Old)

	keys, in, err = sessions.ParseKeys([]byte(`{"clean":true,"trusted":true}`))
	require.NoError(t, err)
	assert.Nil(t, keys)
	assert.False(t, in.Trusted, "a clean profile is never trusted with the sign-in")

	// the sign-in's known files only, and only on a trusted station.
	newKeys := `"old_version":0,"new_key":"` + dataKey('n') + `","new_version":1`
	_, in, err = sessions.ParseKeys([]byte(`{` + newKeys + `,"trusted":true,"steam_sign_in":{"local.vdf":"dG9rZW4=","config/loginusers.vdf":"dXNlcnM="}}`))
	require.NoError(t, err)
	assert.True(t, in.Trusted)
	assert.Equal(t, map[string][]byte{"local.vdf": []byte("token"), "config/loginusers.vdf": []byte("users")}, in.Files)

	_, in, err = sessions.ParseKeys([]byte(`{` + newKeys + `,"steam_sign_in":{"local.vdf":"dG9rZW4="}}`))
	require.NoError(t, err)
	assert.Nil(t, in.Files, "no sign-in for a station the owner does not trust")

	for name, signIn := range map[string]string{
		"another file":   `{"../../.ssh/authorized_keys":"dG9rZW4="}`,
		"not base64":     `{"local.vdf":"!!"}`,
		"an empty file":  `{"local.vdf":""}`,
		"a file too big": `{"local.vdf":"` + strings.Repeat("A", 70_000) + `"}`,
	} {
		_, in, err := sessions.ParseKeys([]byte(`{` + newKeys + `,"trusted":true,"steam_sign_in":` + signIn + `}`))
		require.NoError(t, err, name)
		assert.True(t, in.Trusted, name)
		assert.Nil(t, in.Files, "%s: the game starts without it, Steam asks for the QR", name)
	}

	for name, msg := range map[string]string{
		"not json":            `keys`,
		"no new key":          `{"new_version":1}`,
		"a short new key":     `{"new_key":"AAAA","new_version":1}`,
		"no new version":      `{"new_key":"` + dataKey('n') + `"}`,
		"new not after old":   `{"old_key":"` + dataKey('o') + `","old_version":4,"new_key":"` + dataKey('n') + `","new_version":4}`,
		"an old key for none": `{"old_key":"` + dataKey('o') + `","old_version":0,"new_key":"` + dataKey('n') + `","new_version":1}`,
		"no old key":          `{"old_version":2,"new_key":"` + dataKey('n') + `","new_version":3}`,
	} {
		_, _, err := sessions.ParseKeys([]byte(msg))
		assert.Error(t, err, name)
	}
}
