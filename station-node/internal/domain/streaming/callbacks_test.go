package streaming_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
)

// The session hears the player connect, the codec the browser took and the end of its stream; a
// candidate of the player reaches the connection.
func TestService_TellsTheSessionOfItsStream(t *testing.T) {
	t.Parallel()

	svc := newService()
	media := newUDPMedia(t)
	sink := &signalRecorder{}
	p := newPlayer(t)

	var connected, ended atomic.Bool

	codec := make(chan string, 1)

	require.NoError(t, svc.Start(context.Background(), streaming.StartParams{
		SessionID: testSession, Media: media, Sink: sink,
		OnConnected: func() { connected.Store(true) },
		OnCodec:     func(c string) { codec <- c },
		OnEnded:     func() { ended.Store(true) },
	}))
	t.Cleanup(func() { svc.Stop(testSession) })
	t.Cleanup(sendRTP(t, media.video, 96, []byte{0x65}))

	_ = svc.HandleSignal(streaming.Signal{
		SessionID: testSession, Type: streaming.SignalCandidate,
		Candidate: "candidate:1 1 udp 2130706431 127.0.0.1 9 typ host", SDPMid: "0",
	})

	connect(t, svc, sink, p)

	require.Eventually(t, connected.Load, waitFor, tick)

	select {
	case c := <-codec:
		assert.NotEmpty(t, c)
	case <-time.After(waitFor):
		t.Fatal("no codec")
	}

	require.Eventually(t, func() bool { return p.received(webrtc.RTPCodecTypeVideo) > 0 }, waitFor, tick)
	require.NoError(t, p.conn.Close())
	require.Eventually(t, ended.Load, 40*time.Second, 50*time.Millisecond)
}

// A connection the configuration does not allow is not started.
func TestService_APeerThatCannotBeMade(t *testing.T) {
	t.Parallel()

	svc := streaming.NewService(slog.New(slog.DiscardHandler), streaming.Config{
		H264Profile: "constrained-baseline", ICEServers: []string{"turn:relay.example:3478"},
	})

	err := svc.Start(context.Background(), streaming.StartParams{SessionID: testSession, Media: newUDPMedia(t), Sink: &signalRecorder{}})
	require.ErrorIs(t, err, streaming.ErrPeerFailed)
	assert.False(t, svc.Active(testSession))
}
