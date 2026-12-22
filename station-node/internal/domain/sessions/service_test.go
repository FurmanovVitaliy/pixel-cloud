package sessions_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/adapters/rtp"
	lib "github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	playerData "github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testGameID   = "game-1"
	testGamePath = "/games/Elden Ring/eldenring.exe"
	testEvdev    = "/dev/input/event42"
)

type fakeGames struct{}

// testSteamGameID is a game of the station's Steam library.
const testSteamGameID = "steam-game"

// testSteamLibrary is a station's Steam library: the test game (620), Steam's tools and another
// game, made once for the package's tests, which only read it.
var testSteamLibrary = sync.OnceValue(func() string {
	// Brackets, as an owner may name a library folder: the path is no pattern.
	dir, err := os.MkdirTemp("", "pc-steam-library-[ssd]-")
	if err != nil {
		panic(err)
	}

	for id, folder := range map[string]string{
		"620": "Portal 2", "1628350": "SteamLinuxRuntime_sniper", "228980": "Steamworks Shared", "999": "Other Game",
	} {
		if err := os.MkdirAll(filepath.Join(dir, "steamapps", "common", folder), 0o755); err != nil {
			panic(err)
		}

		manifest := "\"AppState\"\n{\n\t\"appid\"\t\t\"" + id + "\"\n\t\"installdir\"\t\t\"" + folder + "\"\n}\n"
		if err := os.WriteFile(filepath.Join(dir, "steamapps", "appmanifest_"+id+".acf"), []byte(manifest), 0o644); err != nil {
			panic(err)
		}
	}

	_ = os.MkdirAll(filepath.Join(dir, "steamapps", "shadercache", "620"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "libraryfolder.vdf"), []byte("\"libraryfolder\"\n{\n\t\"contentid\"\t\t\"7\"\n}\n"), 0o644)

	return dir
})

func (fakeGames) GetGameByID(_ context.Context, id string) (lib.Game, error) {
	if id == testSteamGameID {
		library := testSteamLibrary()
		return lib.Game{ID: id, Name: "Portal 2", Path: filepath.Join(library, "steamapps", "common", "Portal 2"), SteamAppID: 620, Library: library}, nil
	}

	if id == testBuiltSteamGameID {
		library := testBuiltSteamLibrary()
		return lib.Game{ID: id, Name: "Portal 2", Path: filepath.Join(library, "steamapps", "common", "Portal 2"), SteamAppID: 620, Library: library}, nil
	}

	if id != testGameID {
		return lib.Game{}, errors.New("not found")
	}

	return lib.Game{ID: id, Name: "ELDEN RING: Shadow", Path: testGamePath}, nil
}

// fakePad is a player's pad at testEvdev that takes the player's input and gives no feedback.
type fakePad struct{}

func (fakePad) EvdevPath() string                   { return testEvdev }
func (fakePad) HandleInput(context.Context, []byte) {}
func (fakePad) Feedback(func(data []byte) error)    {}

// fakeResources hands out real resource models and counts what is still held per user.
type fakeResources struct {
	t *testing.T

	mu       sync.Mutex
	held     map[string]int
	allocErr error
	giveErr  error
	// takeGate, when set, holds Take until it is closed; taking, when set, hears each Take
	// that waits there.
	takeGate  chan struct{}
	taking    chan struct{}
	withInput bool
	groups    map[string]*rtp.Group
}

func newFakeResources(t *testing.T) *fakeResources {
	t.Helper()

	return &fakeResources{t: t, held: make(map[string]int), withInput: true}
}

func (f *fakeResources) Take(_ context.Context, userID, _, _ string) (sessions.Held, error) {
	f.mu.Lock()
	gate, taking := f.takeGate, f.taking
	f.mu.Unlock()

	if gate != nil {
		if taking != nil {
			taking <- struct{}{}
		}

		<-gate
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	if f.allocErr != nil {
		return sessions.Held{}, f.allocErr
	}

	f.held[userID]++

	listeners := rtp.NewGroup(rtp.GroupData{
		VideoUDPConn:    listenUDP(f.t),
		AudioUDPConn:    listenUDP(f.t),
		VideoBufferSize: 1500,
		AudioBufferSize: 1500,
	})
	if f.groups == nil {
		f.groups = map[string]*rtp.Group{}
	}

	f.groups[userID] = listeners

	held := sessions.Held{Media: listeners}
	if f.withInput {
		held.Pad = fakePad{}
	}

	return held, nil
}

// listeners is the listener group last handed to the user.
func (f *fakeResources) listeners(userID string) *rtp.Group {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.groups[userID]
}

func (f *fakeResources) Give(_ context.Context, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.held[userID]--

	return f.giveErr
}

func (f *fakeResources) heldBy(userID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.held[userID]
}

func listenUDP(t *testing.T) *net.UDPConn {
	t.Helper()

	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// fakeRunner keeps containers "running" until they are stopped or exited by the test.
type fakeRunner struct {
	mu        sync.Mutex
	runErr    error
	stopErr   error
	removeErr error
	// prefixErr fails RemoveByPrefix, after it removed what it found.
	prefixErr error
	// waitErr fails WaitExit at once, as a daemon that lost the container does.
	waitErr error
	// stopGate, when set, blocks Stop until it is closed.
	stopGate chan struct{}
	specs    []sessions.ContainerSpec
	exited   map[string]chan struct{}
	stopped  []string
	removed  []string
	// leftovers are containers of an earlier run, by name.
	leftovers []string
	// exitCode is what WaitExit gives for every container.
	exitCode int
	// openers are the containers that open a player's directory to the station; they exit
	// at once.
	openers []sessions.ContainerSpec
	// onOpener, when set, does what an opener would before it exits.
	onOpener func(spec sessions.ContainerSpec)
	// outputs are the containers run to their end (Output); each prints output, or fails with
	// outputErr.
	outputs   []sessions.ContainerSpec
	output    string
	outputErr error
	// outputHangs makes Output run until its context ends, as a container that does not exit.
	outputHangs bool
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{exited: make(map[string]chan struct{})}
}

func (f *fakeRunner) Run(_ context.Context, spec sessions.ContainerSpec) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.runErr != nil {
		return "", f.runErr
	}

	id := "container-" + spec.Name
	if spec.Entrypoint != "" {
		if f.onOpener != nil {
			f.onOpener(spec)
		}

		f.openers = append(f.openers, spec)
		exited := make(chan struct{})
		close(exited)
		f.exited[id] = exited

		return id, nil
	}

	f.specs = append(f.specs, spec)
	f.exited[id] = make(chan struct{})

	return id, nil
}

func (f *fakeRunner) Output(ctx context.Context, spec sessions.ContainerSpec) (string, error) {
	f.mu.Lock()
	f.outputs = append(f.outputs, spec)
	output, outputErr, hangs := f.output, f.outputErr, f.outputHangs
	f.mu.Unlock()

	if hangs {
		<-ctx.Done()

		return "", ctx.Err()
	}

	return output, outputErr
}

func (f *fakeRunner) Wait(ctx context.Context, containerID string) error {
	f.mu.Lock()
	exited := f.exited[containerID]
	f.mu.Unlock()

	select {
	case <-exited:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *fakeRunner) WaitExit(ctx context.Context, containerID string) (int, error) {
	f.mu.Lock()
	waitErr := f.waitErr
	f.mu.Unlock()

	if waitErr != nil {
		return -1, waitErr
	}

	if err := f.Wait(ctx, containerID); err != nil {
		return -1, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	return f.exitCode, nil
}

func (f *fakeRunner) Stop(_ context.Context, containerID string, _ time.Duration) error {
	f.mu.Lock()
	f.stopped = append(f.stopped, containerID)
	stopErr, gate := f.stopErr, f.stopGate
	f.mu.Unlock()

	if gate != nil {
		<-gate
	}

	if stopErr != nil {
		return stopErr
	}

	f.mu.Lock()
	_, known := f.exited[containerID]
	f.mu.Unlock()

	if !known {
		return errors.New("no such container: " + containerID)
	}

	f.exit(containerID)

	return nil
}

func (f *fakeRunner) Remove(_ context.Context, container string) error {
	f.mu.Lock()
	f.removed = append(f.removed, container)
	removeErr := f.removeErr
	_, known := f.exited[container]
	f.mu.Unlock()

	if removeErr != nil {
		return removeErr
	}

	if known {
		f.exit(container)
	}

	return nil
}

func (f *fakeRunner) RemoveByPrefix(_ context.Context, prefix string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var removed []string

	kept := f.leftovers[:0]
	for _, name := range f.leftovers {
		if strings.HasPrefix(name, prefix) {
			removed = append(removed, name)
		} else {
			kept = append(kept, name)
		}
	}

	f.leftovers = kept
	f.removed = append(f.removed, removed...)

	return removed, f.prefixErr
}

func (f *fakeRunner) set(change func(*fakeRunner)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	change(f)
}

// exit makes the container end by itself, as when the player closes the game.
func (f *fakeRunner) exit(containerID string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	select {
	case <-f.exited[containerID]:
	default:
		close(f.exited[containerID])
	}
}

// fakeStreamer records which sessions have a stream and in what order calls arrive.
type fakeStreamer struct {
	mu       sync.Mutex
	startErr error
	started  map[string]streaming.StartParams
	stopped  []string
	// ended lists the sessions whose live stream was stopped.
	ended   []string
	signals []streaming.Signal
	// onStop is called on every Stop, for assertions about ordering.
	onStop func(sessionID string)
	// onStart is called after a stream started, before Start returns.
	onStart func(sessionID string)
}

func newFakeStreamer() *fakeStreamer {
	return &fakeStreamer{started: make(map[string]streaming.StartParams)}
}

func (f *fakeStreamer) Start(_ context.Context, params streaming.StartParams) error {
	f.mu.Lock()

	if f.startErr != nil {
		err := f.startErr
		f.mu.Unlock()

		return err
	}

	f.started[params.SessionID] = params
	onStart := f.onStart
	f.mu.Unlock()

	if onStart != nil {
		onStart(params.SessionID)
	}

	return nil
}

func (f *fakeStreamer) HandleSignal(signal streaming.Signal) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.signals = append(f.signals, signal)

	return nil
}

// Stop mirrors the real streamer: the stream that is torn down reports its end.
func (f *fakeStreamer) Stop(sessionID string) {
	f.mu.Lock()
	f.stopped = append(f.stopped, sessionID)

	params, isStreaming := f.started[sessionID]
	if isStreaming {
		f.ended = append(f.ended, sessionID)
	}

	delete(f.started, sessionID)
	onStop := f.onStop
	f.mu.Unlock()

	if onStop != nil {
		onStop(sessionID)
	}

	if isStreaming && params.OnEnded != nil {
		params.OnEnded()
	}
}

// end makes the stream close by itself, as when the player's connection drops.
func (f *fakeStreamer) end(sessionID string) {
	f.mu.Lock()
	params, isStreaming := f.started[sessionID]
	delete(f.started, sessionID)
	f.mu.Unlock()

	if isStreaming && params.OnEnded != nil {
		params.OnEnded()
	}
}

// connect makes the player's connection of the current stream come up.
func (f *fakeStreamer) connect(sessionID string) {
	f.mu.Lock()
	params := f.started[sessionID]
	f.mu.Unlock()
	params.OnConnected()
}

func (f *fakeStreamer) params(sessionID string) streaming.StartParams {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.started[sessionID]
}

func (f *fakeStreamer) isStreaming(sessionID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	_, ok := f.started[sessionID]

	return ok
}

type discardSink struct{}

func (discardSink) SendSignal(streaming.Signal) {}

func newService(t *testing.T, maxSessions int, resources *fakeResources, runner *fakeRunner) (*sessions.Service, string) {
	t.Helper()
	svc, usersDir, _ := newServiceWithStreamer(t, maxSessions, resources, runner)

	return svc, usersDir
}

func newServiceWithStreamer(
	t *testing.T,
	maxSessions int,
	resources *fakeResources,
	runner *fakeRunner,
) (*sessions.Service, string, *fakeStreamer) {
	t.Helper()
	return newServiceWithTimeouts(t, maxSessions, resources, runner, time.Hour, time.Hour)
}

// newServiceWithTimeouts sets how long a session waits for its player.
func newServiceWithTimeouts(
	t *testing.T,
	maxSessions int,
	resources *fakeResources,
	runner *fakeRunner,
	startTimeout, reconnectTimeout time.Duration,
	options ...func(*sessions.Config),
) (*sessions.Service, string, *fakeStreamer) {
	t.Helper()

	streamer := newFakeStreamer()

	usersDir := t.TempDir()

	cfg := sessions.Config{
		MaxSessions:      maxSessions,
		Image:            "pixel-cloud/session:test",
		UsersDir:         usersDir,
		RenderNode:       "/dev/dri/renderD128",
		CardNode:         "/dev/dri/card1",
		NetworkMode:      "host",
		RTPHost:          "127.0.0.1",
		StopTimeout:      time.Second,
		StartTimeout:     startTimeout,
		ReconnectTimeout: reconnectTimeout,
		Video: sessions.VideoConfig{
			Width: 1280, Height: 720, FPS: 30, Bitrate: 3000, GOP: 15, PacketSize: 1200, Profile: "main",
		},
		Audio:     sessions.AudioConfig{Bitrate: 96000, FrameMs: 20},
		PidsLimit: 4096,
		Memory:    "4g",
	}
	for _, option := range options {
		option(&cfg)
	}

	svc := sessions.New(slog.New(slog.DiscardHandler), cfg, fakeGames{}, resources, runner, streamer)
	// Not the host's kernel journal, nor a hash of this test binary: a report is fast and the
	// same on any machine.
	svc.SetReportSources(func(context.Context, time.Time) []byte { return nil }, func() string { return "test-station" })
	svc.SetJournalReadable(true)

	require.NoError(t, svc.Start(context.Background()))
	t.Cleanup(func() { _ = svc.Stop() })

	return svc, usersDir, streamer
}

// start creates the session and starts it the way the player's keys do, with nothing to open.
func start(ctx context.Context, svc *sessions.Service, params sessions.CreateParams) (*sessions.Session, error) {
	if _, err := svc.CreateSession(ctx, params); err != nil {
		return nil, err
	}

	return svc.Launch(ctx, params.SessionID, &playerData.Keys{}, sessions.SteamSignIn{Trusted: true})
}

func createParams(sessionID, username string) sessions.CreateParams {
	return sessions.CreateParams{SessionID: sessionID, Username: username, GameID: testGameID}
}

func TestCreateSession_StartsContainerFromConfigAndResources(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, usersDir := newService(t, 1, resources, runner)

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	require.Len(t, runner.specs, 1)
	spec := runner.specs[0]

	assert.Equal(t, "pixel-cloud-session-session-1", spec.Name)
	assert.Equal(t, "pixel-cloud/session:test", spec.Image)
	assert.Equal(t, fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), spec.User, "without a game user, the station's")
	assert.True(t, spec.Locked)
	assert.Equal(t, 4096, spec.PidsLimit)
	assert.Equal(t, "4g", spec.Memory)
	assert.NotContains(t, spec.Env, "PUID", "the container has no root step to switch users")
	assert.Equal(t, []string{"/dev/dri/renderD128", "/dev/dri/card1", testEvdev}, spec.Devices)
	assert.Equal(t, []sessions.Mount{
		{Source: filepath.Join(usersDir, "alice"), Target: "/home/player"},
		{Source: "/games/Elden Ring", Target: "/game", ReadOnly: true},
	}, spec.Mounts)
	assert.DirExists(t, filepath.Join(usersDir, "alice"))

	assert.Equal(t, "elden-ring-shadow", spec.Env["GAME_ID"])
	assert.Equal(t, "eldenring.exe", spec.Env["GAME_EXEC"])
	assert.Equal(t, "1280", spec.Env["WIDTH"])
	assert.Equal(t, "720", spec.Env["HEIGHT"])
	assert.Equal(t, "30", spec.Env["FPS"])
	assert.Equal(t, "3000", spec.Env["VIDEO_BITRATE"])
	assert.Equal(t, "15", spec.Env["VIDEO_GOP"])
	assert.Equal(t, "1200", spec.Env["VIDEO_PKT_SIZE"])
	assert.Equal(t, "main", spec.Env["VIDEO_PROFILE"])
	assert.Equal(t, "96000", spec.Env["AUDIO_BITRATE"])
	assert.Equal(t, "20", spec.Env["AUDIO_FRAME_MS"])

	assert.NotZero(t, session.VideoPort)
	assert.NotZero(t, session.AudioPort)
	assert.NotEqual(t, session.VideoPort, session.AudioPort)
	assert.Equal(t, testEvdev, session.InputDevice)
	assert.Equal(t, sessions.StatusReady, session.Status)
	assert.Equal(t, 0, svc.AvailableSlots())
}

// Without network the container gets only its own directory of RTP sockets, and the station
// reads the streams from them.
func TestCreateSession_WithoutNetworkStreamsThroughUnixSockets(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	svc, _, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
	})

	_, err = start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	spec := runner.specs[0]
	assert.Equal(t, "none", spec.NetworkMode)

	sessionDir := filepath.Join(socketDir, "session-1")
	assert.Contains(t, spec.Mounts, sessions.Mount{Source: sessionDir, Target: "/run/pixelcloud"})
	assert.Equal(t, "/run/pixelcloud", spec.Env["RTP_SOCKET_DIR"])

	// What the container sends to the video socket is what the stream reads.
	listeners := resources.listeners("alice")
	conn, err := (&net.Dialer{}).DialContext(context.Background(), "unixgram", filepath.Join(sessionDir, "video.sock"))
	require.NoError(t, err)

	defer conn.Close()

	_, err = conn.Write([]byte("rtp"))
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	data, err := listeners.ReadVideoData(ctx)
	require.NoError(t, err)
	assert.Equal(t, []byte("rtp"), data)

	require.NoError(t, listeners.CloseUnixSockets())
	assert.NoDirExists(t, sessionDir)
}

// Whatever reaches the RTP sockets goes to the player, so a socket directory another user
// could prepare is refused: a link or a directory others may write in.
func TestCreateSession_RefusesASocketDirOthersControl(t *testing.T) {
	t.Parallel()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	base, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(base) })

	open := filepath.Join(base, "open")
	require.NoError(t, os.Mkdir(open, 0o700))
	require.NoError(t, os.Chmod(open, 0o777))

	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(t.TempDir(), link))

	for _, dir := range []string{open, link} {
		resources, runner := newFakeResources(t), newFakeRunner()
		svc, _, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
			c.NetworkMode, c.SocketDir = sessions.NetworkNone, dir
		})

		_, err := start(context.Background(), svc, createParams("session-1", "alice"))

		require.Error(t, err, dir)
		assert.Empty(t, runner.specs, "no container starts")
		assert.Zero(t, resources.heldBy("alice"), "the resources go back")
	}
}

// secondaryGroup is a group of the test user besides its primary one, to stand for the game's.
func secondaryGroup(t *testing.T) int {
	t.Helper()

	groups, err := os.Getgroups()
	require.NoError(t, err)

	for _, g := range groups {
		if g != os.Getgid() {
			return g
		}
	}

	t.Skip("the test user has no group besides its primary one")

	return -1
}

// With its own user the game shares the player's directory and the RTP sockets with the
// station through the game's group, and the copy the station restored becomes writable for it.
func TestCreateSession_SharesWithASeparateGameUser(t *testing.T) {
	t.Parallel()
	gameGID := secondaryGroup(t)
	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })
	resources, runner := newFakeResources(t), newFakeRunner()
	gameUID := os.Getuid() + 1
	svc, usersDir, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.GameUID, c.GameGID = gameUID, gameGID
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
	})
	// A copy the station restored earlier, closed to the group.
	userDir := filepath.Join(usersDir, "alice")
	require.NoError(t, os.MkdirAll(filepath.Join(userDir, "prefixes"), 0o700))
	saved := filepath.Join(userDir, "prefixes", "save.dat")
	require.NoError(t, os.WriteFile(saved, []byte("progress"), 0o600))

	_, err = start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	assert.Equal(t, fmt.Sprintf("%d:%d", gameUID, gameGID), runner.specs[0].User)

	for _, path := range []string{userDir, filepath.Join(userDir, "prefixes"), saved, filepath.Join(socketDir, "session-1", "video.sock")} {
		info, statErr := os.Stat(path)
		require.NoError(t, statErr)
		assert.Equal(t, uint32(gameGID), info.Sys().(*syscall.Stat_t).Gid, path)
		assert.Equal(t, os.FileMode(0o060), info.Mode().Perm()&0o060, "the group reads and writes %s", path)
	}

	info, err := os.Stat(userDir)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSetgid, "what the game makes inherits the group")
	info, err = os.Stat(usersDir)
	require.NoError(t, err)
	assert.NotEqual(t, uint32(gameGID), info.Sys().(*syscall.Stat_t).Gid, "users_dir itself stays the station's")
}

// The game may write in the player's directory: a link it leaves there is never followed when
// the station shares the directory, so no file of the station's reaches the game's group.
func TestCreateSession_SharingDoesNotFollowLinks(t *testing.T) {
	t.Parallel()
	gameGID := secondaryGroup(t)
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, usersDir, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.GameUID, c.GameGID = os.Getuid()+1, gameGID
	})
	secret := filepath.Join(t.TempDir(), "station.key")
	require.NoError(t, os.WriteFile(secret, []byte("key"), 0o600))

	userDir := filepath.Join(usersDir, "alice")
	require.NoError(t, os.MkdirAll(userDir, 0o770))
	require.NoError(t, os.Symlink(secret, filepath.Join(userDir, "save.dat")))

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	info, err := os.Stat(secret)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.NotEqual(t, uint32(gameGID), info.Sys().(*syscall.Stat_t).Gid)
}

// A tree deeper than a game makes stops the walk instead of holding a descriptor per level.
func TestCreateSession_RefusesATooDeepPlayerDir(t *testing.T) {
	t.Parallel()
	gameGID := secondaryGroup(t)
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, usersDir, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.GameUID, c.GameGID = os.Getuid()+1, gameGID
	})

	deep := filepath.Join(usersDir, "alice")
	for range 70 {
		deep = filepath.Join(deep, "d")
	}

	require.NoError(t, os.MkdirAll(deep, 0o770))

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))

	require.Error(t, err)
	assert.Empty(t, runner.specs)
}

// A player's directory that is a link someone left is refused, not followed.
func TestCreateSession_RefusesAPlayerDirThatIsALink(t *testing.T) {
	t.Parallel()
	gameGID := secondaryGroup(t)
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, usersDir, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.GameUID, c.GameGID = os.Getuid()+1, gameGID
	})
	elsewhere := t.TempDir()
	require.NoError(t, os.Symlink(elsewhere, filepath.Join(usersDir, "alice")))

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))

	require.Error(t, err)
	info, err := os.Stat(elsewhere)
	require.NoError(t, err)
	assert.NotEqual(t, uint32(gameGID), info.Sys().(*syscall.Stat_t).Gid)
}

func TestCreateSession_RejectsWhenNoSlotIsFree(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	_, err = start(context.Background(), svc, createParams("session-2", "bob"))
	require.ErrorIs(t, err, sessions.ErrNoFreeSlots)
	assert.Equal(t, 0, resources.heldBy("bob"), "a rejected session must not take resources")
	assert.Len(t, runner.specs, 1)
}

func TestCreateSession_RejectsSecondSessionOfSameUser(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 2, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	_, err = start(context.Background(), svc, createParams("session-2", "alice"))
	require.ErrorIs(t, err, sessions.ErrUserHasSession)
	assert.Equal(t, 1, svc.AvailableSlots())
}

func TestCreateSession_RejectsUnsafeNames(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)

	for _, params := range []sessions.CreateParams{
		createParams("session-1", "../etc"),
		createParams("session-1", "ab"),
		createParams("bad id; rm", "alice"),
		createParams("", "alice"),
	} {
		_, err := start(context.Background(), svc, params)
		require.ErrorIs(t, err, sessions.ErrInvalidParams, "%+v", params)
	}

	assert.Empty(t, runner.specs)
	assert.Equal(t, 1, svc.AvailableSlots())
}

func TestCreateSession_ReleasesEverythingWhenContainerFailsToStart(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	runner.runErr = errors.New("image not found")
	svc, _ := newService(t, 1, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.ErrorIs(t, err, sessions.ErrContainerStart)

	assert.Equal(t, 0, resources.heldBy("alice"))
	assert.Equal(t, 1, svc.AvailableSlots())
	assert.Empty(t, svc.List())
	assert.Equal(t, []string{"pixel-cloud-session-session-1"}, runner.removed,
		"a container left behind by a failed run must be removed")

	// The slot and the user are usable again.
	runner.runErr = nil
	_, err = start(context.Background(), svc, createParams("session-2", "alice"))
	require.NoError(t, err)
}

func TestCreateSession_ReleasesResourcesWhenTheyAreIncomplete(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	resources.withInput = false
	svc, _ := newService(t, 1, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.ErrorIs(t, err, sessions.ErrResourcesNotUsable)

	assert.Equal(t, 0, resources.heldBy("alice"))
	assert.Equal(t, 1, svc.AvailableSlots())
	assert.Empty(t, runner.specs)
}

func TestCreateSession_KeepsSlotFreeWhenGameOrResourcesAreMissing(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)

	_, err := start(context.Background(), svc, sessions.CreateParams{
		SessionID: "session-1", Username: "alice", GameID: "unknown",
	})
	require.ErrorIs(t, err, sessions.ErrGameNotFound)

	resources.allocErr = errors.New("no ports left")
	_, err = start(context.Background(), svc, createParams("session-2", "alice"))
	require.ErrorIs(t, err, sessions.ErrAllocationFailed)

	assert.Equal(t, 0, resources.heldBy("alice"))
	assert.Equal(t, 1, svc.AvailableSlots())
}

func TestStopSession_StopsContainerAndFreesSlot(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	require.NoError(t, svc.StopSession(context.Background(), "session-1"))

	assert.Equal(t, []string{session.ContainerID}, runner.stopped)
	assert.Equal(t, 0, resources.heldBy("alice"))
	assert.Equal(t, 1, svc.AvailableSlots())

	require.ErrorIs(t, svc.StopSession(context.Background(), "session-1"), sessions.ErrSessionNotFound)
	assert.Equal(t, 0, resources.heldBy("alice"), "resources must be released exactly once")
}

func TestSession_IsReleasedWhenContainerExitsByItself(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	runner.exit(session.ContainerID)

	require.Eventually(t, func() bool { return svc.AvailableSlots() == 1 }, time.Second, 5*time.Millisecond)
	require.Eventually(t, func() bool { return resources.heldBy("alice") == 0 }, time.Second, 5*time.Millisecond)
	assert.Empty(t, runner.stopped)
}

func TestStop_EndsRunningSessionsAndRejectsNewOnes(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 2, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	_, err = start(context.Background(), svc, createParams("session-2", "bob"))
	require.NoError(t, err)

	require.NoError(t, svc.Stop())

	assert.Len(t, runner.stopped, 2)
	assert.Equal(t, 0, resources.heldBy("alice"))
	assert.Equal(t, 0, resources.heldBy("bob"))

	_, err = start(context.Background(), svc, createParams("session-3", "carol"))
	require.ErrorIs(t, err, sessions.ErrServiceStopped)
}

func TestAvailableSlots_IsZeroWhenSessionsAreDisabled(t *testing.T) {
	t.Parallel()
	svc, _ := newService(t, 0, newFakeResources(t), newFakeRunner())

	assert.Equal(t, 0, svc.AvailableSlots())
	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.ErrorIs(t, err, sessions.ErrNoFreeSlots)
}

func TestCreateSession_KeepsResourcesWhenFailedContainerCannotBeRemoved(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	runner.runErr = errors.New("device busy")
	runner.removeErr = errors.New("docker daemon is down")
	svc, _ := newService(t, 1, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.ErrorIs(t, err, sessions.ErrContainerStart)

	assert.Equal(t, 1, resources.heldBy("alice"),
		"devices and ports of a container that may still exist must not be handed out again")
}

func TestStopSession_ForceRemovesContainerThatDoesNotStop(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	runner.stopErr = errors.New("stop timed out")
	svc, _ := newService(t, 1, resources, runner)

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	require.NoError(t, svc.StopSession(context.Background(), "session-1"))

	assert.Equal(t, []string{session.ContainerID}, runner.removed)
	assert.Equal(t, 0, resources.heldBy("alice"))
	assert.Equal(t, 1, svc.AvailableSlots())
}

func TestStopSession_KeepsSessionAndResourcesWhileContainerStillRuns(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	runner.stopErr = errors.New("stop timed out")
	runner.removeErr = errors.New("docker daemon is down")
	svc, _ := newService(t, 1, resources, runner)

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	require.ErrorIs(t, svc.StopSession(context.Background(), "session-1"), sessions.ErrContainerStillRuns)

	assert.Equal(t, 1, resources.heldBy("alice"), "resources of a running container must stay reserved")
	assert.Equal(t, 0, svc.AvailableSlots())
	require.Len(t, svc.List(), 1)
	assert.Equal(t, sessions.StatusReady, svc.List()[0].Status)

	// Once the container can be stopped, the same session is torn down normally.
	runner.set(func(f *fakeRunner) { f.stopErr, f.removeErr = nil, nil })
	require.NoError(t, svc.StopSession(context.Background(), "session-1"))
	assert.Equal(t, 0, resources.heldBy("alice"))
	assert.Equal(t, 1, svc.AvailableSlots())

	_ = session
}

func TestStopSession_KeepsUserBusyUntilResourcesAreReleased(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 2, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	gate := make(chan struct{})

	runner.set(func(f *fakeRunner) { f.stopGate = gate })

	stopped := make(chan error, 1)
	go func() { stopped <- svc.StopSession(context.Background(), "session-1") }()

	require.Eventually(t, func() bool {
		list := svc.List()
		return len(list) == 1 && list[0].Status == sessions.StatusStopping
	}, time.Second, 5*time.Millisecond)

	// While the old container is being stopped, a new session of the same user would
	// share its per-user resources and lose them to the pending release.
	_, err = start(context.Background(), svc, createParams("session-2", "alice"))
	require.ErrorIs(t, err, sessions.ErrUserHasSession)
	require.ErrorIs(t, svc.StopSession(context.Background(), "session-1"), sessions.ErrSessionStopping)
	assert.Equal(t, 1, resources.heldBy("alice"))

	runner.set(func(f *fakeRunner) { f.stopGate = nil })
	close(gate)
	require.NoError(t, <-stopped)

	assert.Equal(t, 0, resources.heldBy("alice"))

	_, err = start(context.Background(), svc, createParams("session-2", "alice"))
	require.NoError(t, err)
	assert.Equal(t, 1, resources.heldBy("alice"))
}

func TestStartStreaming_ConnectsSessionMediaAndInput(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 1, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	params := streamer.started["session-1"]
	assert.NotNil(t, params.Media, "the stream must read the ports allocated to the session")
	assert.NotNil(t, params.OnInput, "the stream must feed the virtual input of the session")
	assert.NotNil(t, params.Sink)
}

func TestStartStreaming_RejectsUnknownSession(t *testing.T) {
	t.Parallel()
	svc, _, streamer := newServiceWithStreamer(t, 1, newFakeResources(t), newFakeRunner())

	err := svc.StartStreaming(context.Background(), "missing", discardSink{})
	require.ErrorIs(t, err, sessions.ErrSessionNotFound)
	assert.False(t, streamer.isStreaming("missing"))
}

func TestStartStreaming_ReportsStreamerFailure(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 1, resources, runner)
	streamer.startErr = errors.New("no ice")

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	require.ErrorIs(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}), sessions.ErrStreamStart)
	assert.Len(t, svc.List(), 1, "a failed stream must not tear the session down")
}

func TestStopSession_StopsStreamBeforeReleasingItsSockets(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 1, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	heldAtStop := -1
	streamer.onStop = func(string) {
		if heldAtStop == -1 {
			heldAtStop = resources.heldBy("alice")
		}
	}

	require.NoError(t, svc.StopSession(context.Background(), "session-1"))

	assert.Equal(t, 1, heldAtStop, "the stream must be stopped while its sockets are still allocated")
	assert.False(t, streamer.isStreaming("session-1"))
	assert.Equal(t, 0, resources.heldBy("alice"))
}

func TestSession_StreamIsStoppedWhenContainerExitsByItself(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 1, resources, runner)

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	runner.exit(session.ContainerID)

	require.Eventually(t, func() bool { return !streamer.isStreaming("session-1") }, time.Second, 5*time.Millisecond)
	require.Eventually(t, func() bool { return resources.heldBy("alice") == 0 }, time.Second, 5*time.Millisecond)
}

func TestHandleSignal_IsPassedToTheStreamer(t *testing.T) {
	t.Parallel()
	svc, _, streamer := newServiceWithStreamer(t, 1, newFakeResources(t), newFakeRunner())

	signal := streaming.Signal{SessionID: "session-1", Type: streaming.SignalAnswer, SDP: "v=0"}
	require.NoError(t, svc.HandleSignal(signal))
	assert.Equal(t, []streaming.Signal{signal}, streamer.signals)
}

func sessionsGone(svc *sessions.Service) func() bool {
	return func() bool { return len(svc.List()) == 0 }
}

func TestCreateSession_StopsSessionWhenPlayerNeverStarts(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, resources, runner, 50*time.Millisecond, time.Hour)

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	require.Eventually(t, sessionsGone(svc), 2*time.Second, 5*time.Millisecond)
	assert.Equal(t, 0, resources.heldBy("alice"))
	runner.mu.Lock()
	assert.Equal(t, []string{session.ContainerID}, runner.stopped)
	runner.mu.Unlock()
}

func TestStartStreaming_CancelsWaitForPlayer(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, resources, runner, 50*time.Millisecond, time.Hour)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	time.Sleep(200 * time.Millisecond)
	assert.Len(t, svc.List(), 1)
}

func TestPauseSession_StopsStreamAndEndsSessionAfterReconnectTimeout(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 50*time.Millisecond)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	require.NoError(t, svc.PauseSession(context.Background(), "session-1"))
	assert.False(t, streamer.isStreaming("session-1"))
	assert.Len(t, svc.List(), 1, "a paused session keeps its container until the timeout")

	require.Eventually(t, sessionsGone(svc), 2*time.Second, 5*time.Millisecond)
	assert.Equal(t, 0, resources.heldBy("alice"))
}

func TestStartStreaming_AfterPauseKeepsSession(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 100*time.Millisecond)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))
	require.NoError(t, svc.PauseSession(context.Background(), "session-1"))
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))
	streamer.connect("session-1")

	time.Sleep(300 * time.Millisecond)
	assert.Len(t, svc.List(), 1)
	assert.True(t, streamer.isStreaming("session-1"))
}

func TestStreamEnd_StartsWaitForPlayer(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 50*time.Millisecond)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	streamer.end("session-1")

	require.Eventually(t, sessionsGone(svc), 2*time.Second, 5*time.Millisecond)
}

func TestStartStreaming_ReplacesExistingStream(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 1, resources, runner)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	streamer.mu.Lock()
	assert.Equal(t, []string{"session-1"}, streamer.ended, "the old stream must be stopped once")
	streamer.mu.Unlock()
	assert.True(t, streamer.isStreaming("session-1"))
}

func TestStartStreaming_EndOfReplacedStreamIsIgnored(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 50*time.Millisecond)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	first := streamer.params("session-1")

	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))
	streamer.connect("session-1")

	// The replaced stream reports its end late, while the new one is running.
	first.OnEnded()

	time.Sleep(200 * time.Millisecond)
	assert.Len(t, svc.List(), 1)
}

func TestWaitExpiry_AfterSessionIsGoneDoesNothing(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 50*time.Millisecond)

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))
	require.NoError(t, svc.PauseSession(context.Background(), "session-1"))

	runner.exit(session.ContainerID)
	require.Eventually(t, sessionsGone(svc), 2*time.Second, 5*time.Millisecond)

	time.Sleep(150 * time.Millisecond)
	assert.Equal(t, 0, resources.heldBy("alice"), "resources must be released exactly once")
	runner.mu.Lock()
	assert.Empty(t, runner.stopped)
	runner.mu.Unlock()
}

func TestPauseSession_UnknownSessionFails(t *testing.T) {
	t.Parallel()
	svc, _, _ := newServiceWithStreamer(t, 1, newFakeResources(t), newFakeRunner())

	require.ErrorIs(t, svc.PauseSession(context.Background(), "missing"), sessions.ErrSessionNotFound)
}

func TestStartStreaming_StopsSessionWhenPlayerNeverConnects(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 50*time.Millisecond)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	// The offer is lost or the browser is gone: the connection never comes up.
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	require.Eventually(t, sessionsGone(svc), 2*time.Second, 5*time.Millisecond)
	assert.Equal(t, 0, resources.heldBy("alice"))
}

func TestStartStreaming_ConnectedStreamKeepsSession(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 50*time.Millisecond)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))
	streamer.connect("session-1")

	time.Sleep(200 * time.Millisecond)
	assert.Len(t, svc.List(), 1)
}

func TestStartStreaming_ConnectOfReplacedStreamIsIgnored(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 50*time.Millisecond)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	first := streamer.params("session-1")

	require.NoError(t, svc.StartStreaming(context.Background(), "session-1", discardSink{}))

	// The old connection comes up late; the new one never does.
	first.OnConnected()

	require.Eventually(t, sessionsGone(svc), 2*time.Second, 5*time.Millisecond)
}

// A starting station removes the session containers a crashed run left behind, and only
// those.
func TestStart_RemovesSessionContainersOfAPreviousRun(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	runner.leftovers = []string{"pixel-cloud-session-old-1", "someone-else", "pixel-cloud-session-old-2"}

	newService(t, 1, newFakeResources(t), runner)

	assert.ElementsMatch(t, []string{"pixel-cloud-session-old-1", "pixel-cloud-session-old-2"}, runner.removed)
	assert.Equal(t, []string{"someone-else"}, runner.leftovers)
}

// A second station on the same docker, the stream bench's, names its containers from its own
// stem and removes only those: the owner's live game and Steam update stay.
func TestStart_RemovesOnlyContainersOfItsOwnPrefix(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	runner.leftovers = []string{
		"pixel-cloud-session-live", "pixel-cloud-steam-update-1",
		"pixel-cloud-bench-session-old", "pixel-cloud-bench-steam-update-2",
	}

	newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.ContainerPrefix = "pixel-cloud-bench-"
	})

	assert.ElementsMatch(t, []string{"pixel-cloud-bench-session-old", "pixel-cloud-bench-steam-update-2"}, runner.removed)
	assert.ElementsMatch(t, []string{"pixel-cloud-session-live", "pixel-cloud-steam-update-1"}, runner.leftovers)
}

func TestCreateSession_ContainerNameUsesPrefix(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.ContainerPrefix = "pixel-cloud-bench-"
	})

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	require.Len(t, runner.specs, 1)
	assert.Equal(t, "pixel-cloud-bench-session-session-1", runner.specs[0].Name)
}

// The hub hears of every session that ends, once, whether it was stopped or its game exited
// (the player may start another game at once).
func TestSessionEnd_IsReportedOnce(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _ := newService(t, 2, newFakeResources(t), runner)

	var (
		mu    sync.Mutex
		ended []string
	)

	svc.OnSessionEnded(func(id string) {
		mu.Lock()
		defer mu.Unlock()

		ended = append(ended, id)
	})

	endedNow := func() []string {
		mu.Lock()
		defer mu.Unlock()

		return append([]string(nil), ended...)
	}

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	exited, err := start(context.Background(), svc, createParams("session-2", "bob"))
	require.NoError(t, err)

	require.NoError(t, svc.StopSession(context.Background(), "session-1"))
	runner.exit(exited.ContainerID)

	assert.Eventually(t, func() bool { return len(endedNow()) == 2 }, time.Second, 5*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	assert.ElementsMatch(t, []string{"session-1", "session-2"}, endedNow())
}

// fakeSaves records what the session service asks of the saves, in order.
type fakeSaves struct {
	mu     sync.Mutex
	events []string
	runner *fakeRunner
	// restoreErr fails Restore; hasCopy is what the station keeps of the player.
	restoreErr error
	hasCopy    bool
	// keys are those each Restore got; gate, when set, holds Restore until it is closed.
	keys []playerData.Keys
	gate chan struct{}
}

func (f *fakeSaves) Restore(_ context.Context, user string, keys playerData.Keys) error {
	if f.gate != nil {
		<-f.gate
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.keys = append(f.keys, keys)

	f.runner.mu.Lock()
	started := len(f.runner.specs)
	f.runner.mu.Unlock()
	f.events = append(f.events, fmt.Sprintf("restore %s (containers before: %d)", user, started))

	return f.restoreErr
}

func (f *fakeSaves) Hold(user string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.events = append(f.events, "hold "+user)
}

func (f *fakeSaves) Let(user string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.events = append(f.events, "let "+user)
}
func (f *fakeSaves) HasCopy(string) bool { return f.hasCopy }
func (f *fakeSaves) Upload(user string, final bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.events = append(f.events, fmt.Sprintf("upload %s final=%v", user, final))
}
func (f *fakeSaves) Close(time.Duration) {}
func (f *fakeSaves) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.events...)
}

// The player's data comes from the hub before the game starts, and goes there when the
// session pauses and, whole, when it ends.
func TestSessionSaves_RestoreBeforeRunUploadOnPauseAndEnd(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _ := newService(t, 1, newFakeResources(t), runner)
	saves := &fakeSaves{runner: runner}
	svc.WithSaves(saves)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.PauseSession(context.Background(), "session-1"))
	require.NoError(t, svc.StopSession(context.Background(), "session-1"))

	assert.Equal(t, []string{
		"hold alice",
		"restore alice (containers before: 0)",
		"upload alice final=false",
		"upload alice final=true",
	}, saves.got())
}

// Without the hub and with nothing of the player here the game does not start: its final
// upload would replace their progress in the hub with a new game's.
func TestSessionSaves_NoCopyNoHubNoGame(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _ := newService(t, 1, newFakeResources(t), runner)
	saves := &fakeSaves{runner: runner, restoreErr: errors.New("the hub is away")}
	svc.WithSaves(saves)

	_, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.ErrorIs(t, err, sessions.ErrSavesUnavailable)
	assert.Empty(t, runner.specs, "no container")
	assert.Equal(t, []string{"hold alice", "restore alice (containers before: 0)", "let alice"}, saves.got())

	// With the station's own copy the player plays as before.
	saves.hasCopy = true
	_, err = start(context.Background(), svc, createParams("session-2", "alice"))
	require.NoError(t, err)
}

// The session names the game after the hub's catalog name, whatever its folder on the station
// is called; without it, after the station's own name.
func TestCreateSession_GameNamedAfterTheCatalog(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _ := newService(t, 2, newFakeResources(t), runner)

	params := createParams("session-1", "alice")
	params.GameName = "ELDEN RING: Nightreign"
	_, err := start(context.Background(), svc, params)
	require.NoError(t, err)
	_, err = start(context.Background(), svc, createParams("session-2", "bob"))
	require.NoError(t, err)

	runner.mu.Lock()
	defer runner.mu.Unlock()

	assert.Equal(t, "elden-ring-nightreign", runner.specs[0].Env["GAME_ID"])
	assert.Equal(t, "elden-ring-shadow", runner.specs[1].Env["GAME_ID"])
}

// Programs make some of a player's files closed to everyone but the game's user; before the
// station reads the directory — each upload — a container opens them as that user, with
// the player's directory and nothing else.
func TestSessionSaves_GameUserOpensItsFilesBeforeEachUpload(t *testing.T) {
	t.Parallel()
	gameGID := secondaryGroup(t)
	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	socketDir, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(socketDir) })

	runner := newFakeRunner()
	gameUID := os.Getuid() + 1
	svc, usersDir, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.GameUID, c.GameGID = gameUID, gameGID
		c.NetworkMode, c.SocketDir = sessions.NetworkNone, socketDir
	})
	svc.WithSaves(&fakeSaves{runner: runner})

	_, err = start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)
	// Before the game: what the station restored becomes the game's own.
	require.Len(t, runner.openers, 1, "a new directory has nothing of a game's to open")
	give := runner.openers[0]
	assert.Equal(t, "0:0", give.User)
	assert.Equal(t, []string{"CHOWN", "DAC_READ_SEARCH"}, give.Caps)
	assert.True(t, give.Locked)
	assert.Equal(t, sessions.NetworkNone, give.NetworkMode)
	assert.Empty(t, give.Devices)
	assert.Equal(t, []sessions.Mount{{Source: filepath.Join(usersDir, "alice"), Target: "/data"}}, give.Mounts)
	assert.Equal(t, "chown", give.Entrypoint)
	assert.Equal(t, []string{"-R", "-h", fmt.Sprintf("%d:%d", gameUID, gameGID), "/data"}, give.Args)

	require.NoError(t, svc.PauseSession(context.Background(), "session-1"))
	require.NoError(t, svc.StopSession(context.Background(), "session-1"))

	require.Len(t, runner.openers, 3)

	for _, spec := range runner.openers[1:] {
		assert.Equal(t, fmt.Sprintf("%d:%d", gameUID, gameGID), spec.User)
		assert.Equal(t, sessions.NetworkNone, spec.NetworkMode)
		assert.True(t, spec.Locked)
		assert.Empty(t, spec.Devices)
		assert.Equal(t, []sessions.Mount{{Source: filepath.Join(usersDir, "alice"), Target: "/data"}}, spec.Mounts)
		assert.Equal(t, "chmod", spec.Entrypoint)
		assert.Equal(t, []string{"-R", "g+rwX", "/data"}, spec.Args)
	}
}

func TestSessionLogs_LastSessionsAreKeptWhenItEnds(t *testing.T) {
	t.Parallel()
	resources, runner := newFakeResources(t), newFakeRunner()
	logsDir := filepath.Join(t.TempDir(), "last-session-logs")
	svc, usersDir, _ := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, time.Hour,
		func(cfg *sessions.Config) { cfg.LogsDir = logsDir })
	require.NoError(t, os.MkdirAll(logsDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(logsDir, "old.log"), []byte("previous session"), 0o600))

	session, err := start(context.Background(), svc, createParams("session-1", "alice"))
	require.NoError(t, err)

	logs := filepath.Join(usersDir, "alice", "logs")
	require.NoError(t, os.MkdirAll(logs, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(logs, "session.log"), []byte("failed with status 1 at line 117\n"), 0o600))

	runner.exit(session.ContainerID)

	require.Eventually(t, func() bool {
		kept, err := os.ReadFile(filepath.Join(logsDir, "session.log"))
		return err == nil && string(kept) == "failed with status 1 at line 117\n"
	}, time.Second, 5*time.Millisecond)
	assert.NoFileExists(t, filepath.Join(logsDir, "old.log"))
}

func TestKeepLogs_TakesOnlyRegularFiles(t *testing.T) {
	t.Parallel()
	src, dst := filepath.Join(t.TempDir(), "logs"), filepath.Join(t.TempDir(), "kept")
	secret := filepath.Join(t.TempDir(), "station.key")
	require.NoError(t, os.WriteFile(secret, []byte("secret"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(src, "nested"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(src, "game.log"), []byte("game"), 0o600))
	require.NoError(t, os.Symlink(secret, filepath.Join(src, "link.log")))
	require.NoError(t, syscall.Mkfifo(filepath.Join(src, "pipe.log"), 0o600))

	require.NoError(t, sessions.KeepLogs(src, dst))

	entries, err := os.ReadDir(dst)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "game.log", entries[0].Name())
}

func TestKeepLogs_LinkedDirectoryIsRefused(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "station.key"), []byte("secret"), 0o600))
	src, dst := filepath.Join(t.TempDir(), "logs"), filepath.Join(t.TempDir(), "kept")
	require.NoError(t, os.Symlink(outside, src))

	require.Error(t, sessions.KeepLogs(src, dst))

	assert.NoDirExists(t, dst)
}

func TestKeepLogs_LongLogKeepsItsEnd(t *testing.T) {
	t.Parallel()
	src, dst := filepath.Join(t.TempDir(), "logs"), filepath.Join(t.TempDir(), "kept")
	require.NoError(t, os.MkdirAll(src, 0o700))

	long := strings.Repeat("x", sessions.KeptLogBytes) + "the end\n"
	require.NoError(t, os.WriteFile(filepath.Join(src, "game.log"), []byte(long), 0o600))

	require.NoError(t, sessions.KeepLogs(src, dst))

	kept, err := os.ReadFile(filepath.Join(dst, "game.log"))
	require.NoError(t, err)
	assert.Len(t, kept, sessions.KeptLogBytes)
	assert.True(t, strings.HasSuffix(string(kept), "the end\n"))
}
