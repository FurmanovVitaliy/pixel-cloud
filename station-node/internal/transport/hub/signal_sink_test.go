package hub

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHubSignalSink_MapsOfferAndCandidate(t *testing.T) {
	t.Parallel()

	ch := make(chan *link.WrtcSignalMessage, 2)
	sink := newHubSignalSink(context.Background(), slog.New(slog.DiscardHandler), ch)

	sink.SendSignal(streaming.Signal{SessionID: "session-1", Type: streaming.SignalOffer, SDP: "v=0"})
	sink.SendSignal(streaming.Signal{
		SessionID: "session-1", Type: streaming.SignalCandidate,
		Candidate: "candidate:1 1 udp 1 127.0.0.1 5000 typ host", SDPMid: "0", SDPMLineIndex: 1,
	})

	require.Len(t, ch, 2)
	assert.Equal(t, &link.WrtcSignalMessage{
		SessionID: "session-1", MessageType: link.WrtcSignalMessageTypeOffer, Payload: "v=0",
	}, <-ch)
	assert.Equal(t, &link.WrtcSignalMessage{
		SessionID: "session-1", MessageType: link.WrtcSignalMessageTypeCandidate,
		Payload: "candidate:1 1 udp 1 127.0.0.1 5000 typ host", SDPMid: "0", SDPMLineIndex: 1,
	}, <-ch)
}

func TestHubSignalSink_DropsGatheringComplete(t *testing.T) {
	t.Parallel()

	ch := make(chan *link.WrtcSignalMessage, 1)
	sink := newHubSignalSink(context.Background(), slog.New(slog.DiscardHandler), ch)

	sink.SendSignal(streaming.Signal{SessionID: "session-1", Type: streaming.SignalGatheringComplete})

	assert.Empty(t, ch)
}

func TestHubSignalSink_DoesNotBlockWhenChannelFull(t *testing.T) {
	t.Parallel()

	ch := make(chan *link.WrtcSignalMessage, 1)
	ch <- &link.WrtcSignalMessage{}

	sink := newHubSignalSink(context.Background(), slog.New(slog.DiscardHandler), ch)

	sent := make(chan struct{})

	go func() {
		sink.SendSignal(streaming.Signal{SessionID: "session-1", Type: streaming.SignalOffer, SDP: "v=0"})
		close(sent)
	}()

	select {
	case <-sent:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("SendSignal blocked on a full channel")
	}
}

func TestHubSignalSink_DropsAfterStationStopped(t *testing.T) {
	t.Parallel()

	ch := make(chan *link.WrtcSignalMessage, 1)
	ctx, cancel := context.WithCancel(context.Background())
	sink := newHubSignalSink(ctx, slog.New(slog.DiscardHandler), ch)

	cancel()

	sink.SendSignal(streaming.Signal{SessionID: "session-1", Type: streaming.SignalOffer, SDP: "v=0"})

	assert.Empty(t, ch)
}
