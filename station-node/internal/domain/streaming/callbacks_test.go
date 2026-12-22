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

// The offer carries only the codecs the session image encodes, of those the config allows; H.264
// always.
func TestService_KeepCodecsNarrowsTheOffer(t *testing.T) {
	t.Parallel()

	svc := streaming.NewService(slog.New(slog.DiscardHandler), streaming.Config{
		H264Profile: "constrained-baseline", IncludeLoopback: true, H265: true, AV1: true,
	})

	offer := func() string {
		t.Helper()

		sink := &signalRecorder{}
		require.NoError(t, svc.Start(context.Background(), streaming.StartParams{SessionID: testSession, Media: newUDPMedia(t), Sink: sink}))

		defer svc.Stop(testSession)

		offers := sink.ofType(streaming.SignalOffer)
		require.Len(t, offers, 1)

		return offers[0].SDP
	}

	sdp := offer()
	assert.Contains(t, sdp, "H264/90000")
	assert.Contains(t, sdp, "H265/90000", "before the check, what the config allows")
	assert.Contains(t, sdp, "AV1/90000")

	svc.KeepCodecs([]string{"h264", "h265"})

	sdp = offer()
	assert.Contains(t, sdp, "H264/90000")
	assert.Contains(t, sdp, "H265/90000")
	assert.NotContains(t, sdp, "AV1/90000", "a GPU without AV1 encoding")

	svc.KeepCodecs(nil)

	sdp = offer()
	assert.Contains(t, sdp, "H264/90000", "H.264 is offered anyway")
	assert.NotContains(t, sdp, "H265/90000")

	// A codec the config does not allow stays off, whatever the GPU encodes.
	narrow := streaming.NewService(slog.New(slog.DiscardHandler), streaming.Config{H264Profile: "constrained-baseline", IncludeLoopback: true})
	narrow.KeepCodecs([]string{"h264", "h265", "av1"})

	sink := &signalRecorder{}
	require.NoError(t, narrow.Start(context.Background(), streaming.StartParams{SessionID: testSession, Media: newUDPMedia(t), Sink: sink}))
	t.Cleanup(func() { narrow.Stop(testSession) })
	require.Len(t, sink.ofType(streaming.SignalOffer), 1)
	assert.NotContains(t, sink.ofType(streaming.SignalOffer)[0].SDP, "H265/90000")
	assert.NotContains(t, sink.ofType(streaming.SignalOffer)[0].SDP, "AV1/90000")
}
