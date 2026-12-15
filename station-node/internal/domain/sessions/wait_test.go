package sessions_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// Without a start timeout a created session waits for its player as long as it takes.
func TestWait_NoTimeoutNoWait(t *testing.T) {
	t.Parallel()

	resources := newFakeResources(t)
	svc, _, _ := newServiceWithTimeouts(t, 1, resources, newFakeRunner(), 0, time.Hour)

	_, err := svc.CreateSession(context.Background(), createParams("s1", "alice"))
	require.NoError(t, err)

	time.Sleep(20 * time.Millisecond)
	assert.Equal(t, 1, resources.heldBy("alice"))
}

// A session whose player did not come back and whose container does not stop stays; the
// failure is logged.
func TestWait_ASessionThatDoesNotStop(t *testing.T) {
	t.Parallel()

	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithTimeouts(t, 1, resources, runner, time.Hour, 20*time.Millisecond)

	_, err := start(context.Background(), svc, createParams("s1", "alice"))
	require.NoError(t, err)
	runner.set(func(r *fakeRunner) { r.stopErr, r.removeErr = errors.New("stuck"), errors.New("stuck") })

	require.NoError(t, svc.StartStreaming(context.Background(), "s1", discardSink{}))
	streamer.end("s1")

	require.Eventually(t, func() bool {
		runner.mu.Lock()
		defer runner.mu.Unlock()

		return len(runner.stopped) > 0
	}, time.Second, 5*time.Millisecond)
	assert.Equal(t, 1, resources.heldBy("alice"), "its resources stay reserved")
}

// A container the daemon lost is removed before the session is let go; one that cannot be
// removed keeps the session's resources, and resources that cannot be given back are logged.
func TestWatch_AContainerTheDaemonLost(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*fakeRunner, *fakeResources){
		"removed":        func(*fakeRunner, *fakeResources) {},
		"not removed":    func(r *fakeRunner, _ *fakeResources) { r.removeErr = errors.New("stuck") },
		"not given back": func(_ *fakeRunner, res *fakeResources) { res.giveErr = errors.New("ports busy") },
	} {
		resources, runner := newFakeResources(t), newFakeRunner()
		runner.waitErr = errors.New("the daemon lost it")
		change(runner, resources)

		svc, _ := newService(t, 1, resources, runner)
		_, err := start(context.Background(), svc, createParams("s1", "alice"))
		require.NoError(t, err, name)

		if name == "not removed" {
			time.Sleep(20 * time.Millisecond)
			assert.Equal(t, 1, resources.heldBy("alice"), name)

			continue
		}

		require.Eventually(t, sessionsGone(svc), time.Second, 5*time.Millisecond, name)
	}
}

// A starting station removes what a crashed one left: its containers, its Steam updates and its
// clean profiles; a daemon that fails to remove them is logged.
func TestStart_RemovesWhatACrashLeft(t *testing.T) {
	t.Parallel()

	users := filepath.Join(t.TempDir(), "users [ssd]") // the owner's path is no pattern
	clean := filepath.Join(users, ".clean-s1")
	require.NoError(t, os.MkdirAll(filepath.Join(clean, "drive_c"), 0o700))

	runner := newFakeRunner()
	runner.leftovers = []string{"pixel-cloud-session-s0"}
	runner.prefixErr = errors.New("daemon busy")

	svc := sessions.New(slog.New(slog.DiscardHandler), sessions.Config{UsersDir: users}, fakeGames{}, newFakeResources(t), runner, newFakeStreamer())
	require.NoError(t, svc.Start(context.Background()))
	t.Cleanup(func() { _ = svc.Stop() })

	assert.NoDirExists(t, clean)
}
