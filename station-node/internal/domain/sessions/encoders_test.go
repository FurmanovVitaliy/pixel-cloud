package sessions_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// encoderStation starts a station with maxSessions slots that finds the session image's encoders
// when found is set, retry after a check that failed.
func encoderStation(t *testing.T, maxSessions int, runner *fakeRunner, found func([]string), retry time.Duration) *sessions.Service {
	t.Helper()

	svc := sessions.New(slog.New(slog.DiscardHandler), sessions.Config{
		MaxSessions: maxSessions, Image: "pixel-cloud/session:test", UsersDir: t.TempDir(),
		RenderNode: "/dev/dri/renderD128", NetworkMode: sessions.NetworkNone,
	}, fakeGames{}, newFakeResources(t), runner, newFakeStreamer())
	svc.SetJournalReadable(true)
	svc.SetEncodersRetry(retry)

	if found != nil {
		svc.WithEncoders(found)
	}

	require.NoError(t, svc.Start(context.Background()))
	t.Cleanup(func() { _ = svc.Stop() })

	return svc
}

// startFindingEncoders starts a station that finds the session image's encoders; the codecs it
// finds come on the channel.
func startFindingEncoders(t *testing.T, runner *fakeRunner) (*sessions.Service, <-chan []string) {
	t.Helper()

	found := make(chan []string, 1)

	return encoderStation(t, 1, runner, func(codecs []string) { found <- codecs }, 10*time.Millisecond), found
}

func codecsFound(t *testing.T, found <-chan []string) []string {
	t.Helper()

	select {
	case codecs := <-found:
		return codecs
	case <-time.After(5 * time.Second):
		t.Fatal("no codecs found")

		return nil
	}
}

func encoderProblems(svc *sessions.Service) []string {
	var problems []string

	for _, p := range svc.Health().Problems {
		if strings.Contains(p, "session image encodes") {
			problems = append(problems, p)
		}
	}

	return problems
}

// The station asks the session image, as a locked session on the render node, which codecs it
// encodes; the owner's panel sees them among the versions. A name the station does not know is
// dropped.
func TestEncoders_TheSessionImageIsAsked(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	runner.output = "h264,vp9,h265\n"

	svc, found := startFindingEncoders(t, runner)
	assert.Equal(t, []string{"h264", "h265"}, codecsFound(t, found))

	runner.mu.Lock()
	require.Len(t, runner.outputs, 1)
	spec, removed := runner.outputs[0], append([]string(nil), runner.removed...)
	runner.mu.Unlock()

	assert.Equal(t, "pixel-cloud-encoders", spec.Name)
	assert.Contains(t, removed, "pixel-cloud-encoders", "the container of a check that ran out of time goes first")
	assert.Equal(t, "pixel-cloud/session:test", spec.Image)
	assert.Equal(t, "/opt/pixel-cloud/va-encoders.sh", spec.Entrypoint)
	assert.Equal(t, sessions.NetworkNone, spec.NetworkMode)
	assert.True(t, spec.Locked)
	assert.Equal(t, []string{"/dev/dri/renderD128"}, spec.Devices)
	assert.Equal(t, "/tmp", spec.Env["HOME"], "a session's home is not there")

	assert.Equal(t, "h264,h265", svc.Health().Versions["encoders"])
	assert.Empty(t, encoderProblems(svc))
}

// A check that fails — the image is not pulled yet — is the owner's problem until one succeeds;
// meanwhile the browser is offered what the config allows.
func TestEncoders_ACheckThatFailsIsMadeAgain(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	runner.outputErr = errors.New("docker run: No such image: pixel-cloud/session:test")

	svc, found := startFindingEncoders(t, runner)

	require.Eventually(t, func() bool { return len(encoderProblems(svc)) == 1 }, 5*time.Second, 5*time.Millisecond)
	assert.Contains(t, encoderProblems(svc)[0], "No such image")
	assert.NotContains(t, svc.Health().Versions, "encoders")

	runner.set(func(f *fakeRunner) { f.outputErr, f.output = nil, "h264,h265,av1\n" })

	assert.Equal(t, []string{"h264", "h265", "av1"}, codecsFound(t, found))
	assert.Empty(t, encoderProblems(svc))
}

// A GPU without H.264 encoding cannot stream at all: the owner is told.
func TestEncoders_NoH264(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()

	svc, found := startFindingEncoders(t, runner)
	assert.Empty(t, codecsFound(t, found))
	assert.Equal(t, []string{"the session image encodes no H.264 on this GPU (VA-API): sessions cannot stream"}, encoderProblems(svc))
	assert.Empty(t, svc.Health().Versions["encoders"])
}

// A station that does not encode on the GPU, or has no game slots, asks nothing.
func TestEncoders_NotAsked(t *testing.T) {
	t.Parallel()

	runner := newFakeRunner()
	plain := encoderStation(t, 1, runner, nil, time.Millisecond)
	require.NoError(t, plain.Stop())

	idle := encoderStation(t, 0, runner, func([]string) { t.Error("a station without slots found encoders") }, time.Millisecond)
	require.NoError(t, idle.Stop())

	runner.mu.Lock()
	defer runner.mu.Unlock()

	assert.Empty(t, runner.outputs)
	assert.Empty(t, encoderProblems(plain))
}

// A station that stops ends its check, whether the container is still running or the station waits
// to check again.
func TestEncoders_TheStationStops(t *testing.T) {
	t.Parallel()

	found := func([]string) { t.Error("a stopped station found encoders") }

	hanging := newFakeRunner()
	hanging.outputHangs = true
	running := encoderStation(t, 1, hanging, found, time.Millisecond)
	require.Eventually(t, func() bool {
		hanging.mu.Lock()
		defer hanging.mu.Unlock()

		return len(hanging.outputs) == 1
	}, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, running.Stop())

	failing := newFakeRunner()
	failing.outputErr = errors.New("docker down")
	waiting := encoderStation(t, 1, failing, found, time.Hour)
	require.Eventually(t, func() bool { return len(encoderProblems(waiting)) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, waiting.Stop())
}
