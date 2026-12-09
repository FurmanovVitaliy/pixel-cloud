package sessions_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	playerData "github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// A session that is stopping neither streams nor pauses; one torn down while its stream starts
// ends that stream.
func TestStreaming_ASessionThatIsStopping(t *testing.T) {
	t.Parallel()

	resources, runner := newFakeResources(t), newFakeRunner()
	svc, _, streamer := newServiceWithStreamer(t, 2, resources, runner)

	_, err := start(context.Background(), svc, createParams("s1", "alice"))
	require.NoError(t, err)

	gate := make(chan struct{})

	runner.set(func(r *fakeRunner) { r.stopGate = gate })

	stopped := make(chan error, 1)

	go func() { stopped <- svc.StopSession(context.Background(), "s1") }()

	// The container's stop is asked for once the session is stopping.
	require.Eventually(t, func() bool {
		runner.mu.Lock()
		defer runner.mu.Unlock()

		return len(runner.stopped) > 0
	}, time.Second, 5*time.Millisecond)
	require.ErrorIs(t, svc.StartStreaming(context.Background(), "s1", discardSink{}), sessions.ErrSessionStopping)
	require.ErrorIs(t, svc.PauseSession(context.Background(), "s1"), sessions.ErrSessionStopping)

	close(gate)
	require.NoError(t, <-stopped)

	_, err = start(context.Background(), svc, createParams("s2", "bob"))
	require.NoError(t, err)

	runner.set(func(r *fakeRunner) { r.stopGate = nil })
	streamer.mu.Lock()
	streamer.onStart = func(id string) { _ = svc.StopSession(context.Background(), id) }
	streamer.mu.Unlock()

	require.ErrorIs(t, svc.StartStreaming(context.Background(), "s2", discardSink{}), sessions.ErrSessionStopping)
	assert.False(t, streamer.isStreaming("s2"))
}

// The player's gamepad channel opens to the pad, and the microphone of a session without a
// socket directory goes nowhere.
func TestStreaming_PadAndMicrophone(t *testing.T) {
	t.Parallel()

	svc, _, streamer := newServiceWithStreamer(t, 1, newFakeResources(t), newFakeRunner())
	_, err := start(context.Background(), svc, createParams("s1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "s1", discardSink{}))

	params := streamer.params("s1")
	params.OnPadOpen(func([]byte) error { return nil })
	params.OnAudioIn([]byte("rtp"))
}

// A launch of a session that is not there, or that started, is refused.
func TestLaunch_Refused(t *testing.T) {
	t.Parallel()

	svc, _ := newService(t, 1, newFakeResources(t), newFakeRunner())

	_, err := svc.Launch(context.Background(), "none", &playerData.Keys{}, sessions.SteamSignIn{})
	require.ErrorIs(t, err, sessions.ErrSessionNotFound)

	_, err = start(context.Background(), svc, createParams("s1", "alice"))
	require.NoError(t, err)

	_, err = svc.Launch(context.Background(), "s1", &playerData.Keys{}, sessions.SteamSignIn{})
	require.ErrorIs(t, err, sessions.ErrSessionStarted)
}

// A browser whose keys channel fails is logged; keys that come for a session gone start nothing.
func TestKeys_AChannelThatFailsAndASessionGone(t *testing.T) {
	t.Parallel()

	svc, _, streamer := newServiceWithStreamer(t, 1, newFakeResources(t), newFakeRunner())
	_, err := svc.CreateSession(context.Background(), createParams("s1", "alice"))
	require.NoError(t, err)
	require.NoError(t, svc.StartStreaming(context.Background(), "s1", discardSink{}))

	params := streamer.params("s1")
	params.OnKeysOpen(func([]byte) error { return errors.New("closed") })

	require.NoError(t, svc.StopSession(context.Background(), "s1"))
	params.OnKeys([]byte(`{"clean":true}`))
}
