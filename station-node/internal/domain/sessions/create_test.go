package sessions_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// A session id in use is refused; so is a second session of a player whose first is still being
// made.
func TestCreateSession_RefusesWhatIsTaken(t *testing.T) {
	t.Parallel()

	resources := newFakeResources(t)
	svc, _ := newService(t, 3, resources, newFakeRunner())

	_, err := svc.CreateSession(context.Background(), createParams("s1", "alice"))
	require.NoError(t, err)

	_, err = svc.CreateSession(context.Background(), createParams("s1", "bob"))
	require.ErrorIs(t, err, sessions.ErrSessionExists)

	gate := make(chan struct{})

	resources.mu.Lock()
	resources.takeGate = gate
	resources.mu.Unlock()

	// Two at once: whichever reserves first waits in Take, the other is refused at once.
	results := make(chan error, 2)

	for _, id := range []string{"s2", "s3"} {
		go func() {
			_, err := svc.CreateSession(context.Background(), createParams(id, "bob"))
			results <- err
		}()
	}

	require.ErrorIs(t, <-results, sessions.ErrUserHasSession)
	close(gate)
	require.NoError(t, <-results)
}

// A station stopped while a session is being made gives back what the session took; the
// player's data is let go.
func TestCreateSession_StoppedMeanwhile(t *testing.T) {
	t.Parallel()

	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _ := newService(t, 1, resources, runner)

	saves := &fakeSaves{runner: runner}
	svc.WithSaves(saves)

	gate, taking := make(chan struct{}), make(chan struct{}, 1)
	resources.takeGate, resources.taking = gate, taking

	done := make(chan error, 1)

	go func() {
		_, err := svc.CreateSession(context.Background(), createParams("s1", "alice"))
		done <- err
	}()

	<-taking

	require.NoError(t, svc.Stop())
	close(gate)

	require.ErrorIs(t, <-done, sessions.ErrServiceStopped)
	assert.Equal(t, 0, resources.heldBy("alice"))
}

// A session whose resources are not there lets the player's data go.
func TestCreateSession_FailsAndLetsTheDataGo(t *testing.T) {
	t.Parallel()

	resources, runner := newFakeResources(t), newFakeRunner()
	resources.allocErr = errors.New("no ports")
	svc, _ := newService(t, 1, resources, runner)

	saves := &fakeSaves{runner: runner}
	svc.WithSaves(saves)

	_, err := svc.CreateSession(context.Background(), createParams("s1", "alice"))
	require.Error(t, err)
	assert.Contains(t, saves.got(), "let alice")
}

// socketsService makes sessions through sockets under a root whose path is pad bytes long, and
// keeps their logs.
func socketsService(t *testing.T, resources *fakeResources, pad int) (*sessions.Service, *fakeStreamer) {
	t.Helper()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	base, err := os.MkdirTemp("", "pc-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(base) })

	root := filepath.Join(base, strings.Repeat("r", pad-len(base)-1))
	logs := t.TempDir()
	svc, _, streamer := newServiceWithTimeouts(t, 2, resources, newFakeRunner(), time.Hour, time.Hour, func(c *sessions.Config) {
		c.NetworkMode, c.SocketDir, c.LogsDir = sessions.NetworkNone, root, logs
	})

	return svc, streamer
}

// A socket path longer than a unix socket can be fails the session, and what it took is given
// back.
func TestCreateSession_SocketPathsTooLong(t *testing.T) {
	t.Parallel()

	id := strings.Repeat("s", 33)

	for name, dirLen := range map[string]int{"the encoder's control": 94, "the RTP sockets": 100} {
		resources := newFakeResources(t)
		resources.giveErr = errors.New("ports busy")
		svc, _ := socketsService(t, resources, dirLen-1-len(id))

		_, err := svc.CreateSession(context.Background(), createParams(id, "alice"))
		require.ErrorIs(t, err, sessions.ErrResourcesNotUsable, name)
	}
}

// An encoder nobody can ask for a key frame sends one at least every two seconds; a game whose
// name has no letter or digit is named game.
func TestCreateSession_GOPAndSlugWithoutSockets(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.Video.GOP = 200
	})

	params := createParams("s1", "alice")
	params.GameName = "!!!"
	_, err := start(context.Background(), svc, params)
	require.NoError(t, err)

	spec := specOf(runner, "s1")
	assert.Equal(t, "60", spec.Env["VIDEO_GOP"])
	assert.Equal(t, "game", spec.Env["GAME_ID"])
}

// A player's directory the game's user cannot be given fails the start.
func TestLaunch_TheDirectoryIsNotGivenToTheGame(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.GameUID, c.GameGID = os.Getuid()+1, os.Getgid()
	})
	runner.runErr = errors.New("docker down")

	_, err := start(context.Background(), svc, createParams("s1", "alice"))
	require.ErrorIs(t, err, sessions.ErrUserDirFailed)
}

// A software session leaves empty GPU device paths out of the container spec and sets MEDIA_DRIVER.
func TestCreateSession_SoftwareMediaOmitsEmptyDevices(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	svc, _, _ := newServiceWithTimeouts(t, 1, newFakeResources(t), runner, time.Hour, time.Hour, func(c *sessions.Config) {
		c.RenderNode = ""
		c.CardNode = ""
		c.MediaDriver = "software"
	})

	_, err := start(context.Background(), svc, createParams("s1", "alice"))
	require.NoError(t, err)

	spec := specOf(runner, "s1")
	assert.Len(t, spec.Devices, 1)
	assert.Equal(t, "software", spec.Env["MEDIA_DRIVER"])
}

// A session that wrote no logs leaves none; the microphone of a session with sockets reaches its
// helper's socket.
func TestSession_NoLogsAndTheMicrophone(t *testing.T) {
	t.Parallel()

	svc, streamer := socketsService(t, newFakeResources(t), 40)

	_, err := start(context.Background(), svc, createParams("s1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "s1", discardSink{}))
	streamer.params("s1").OnAudioIn([]byte("rtp"))
	require.NoError(t, svc.StopSession(context.Background(), "s1"))
}
