package stations_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubSignalingBus struct {
	subCalls atomic.Int32
	unsub    atomic.Int32
}

func (b *stubSignalingBus) SubscribeStation(_ context.Context, _ string, _ chan<- *stations.WebRTCSignalingMessage) func() {
	b.subCalls.Add(1)
	return func() { b.unsub.Add(1) }
}

func TestSignalingService_EdgeCasesAndBus(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	svc := stations.NewSignalingService(slog.New(slog.DiscardHandler), time.Minute)
	bus := &stubSignalingBus{}
	svc.WithSignalingBus(bus)

	// Unknown station / session operations must fail cleanly without panicking.
	_, err := svc.GetStationConnection("missing")
	require.ErrorIs(t, err, stations.ErrStationNotFound)
	_, err = svc.CreateSession(ctx, "s1", "missing", 1, "g1")
	require.ErrorIs(t, err, stations.ErrStationNotFound)
	_, err = svc.GetSession("missing")
	require.ErrorIs(t, err, stations.ErrSignalingStreamNotFound)
	require.ErrorIs(t, svc.CloseSession(ctx, "missing"), stations.ErrSignalingStreamNotFound)
	_, err = svc.AttachClient("missing")
	require.ErrorIs(t, err, stations.ErrSignalingStreamNotFound)
	svc.DropQueuedMessages("missing")
	svc.DetachClient("missing")
	svc.UnregisterStation(ctx, "missing")

	// RegisterStation twice: second call is a no-op and does not double-subscribe to bus.
	require.NoError(t, svc.RegisterStation(ctx, "st-1"))
	require.NoError(t, svc.RegisterStation(ctx, "st-1"))
	assert.Equal(t, int32(1), bus.subCalls.Load())

	conn, err := svc.GetStationConnection("st-1")
	require.NoError(t, err)

	// CreateSession + duplicate CreateSession.
	stream, err := svc.CreateSession(ctx, "sess-1", "st-1", 42, "g1")
	require.NoError(t, err)
	_, err = svc.CreateSession(ctx, "sess-1", "st-1", 42, "g1")
	require.ErrorIs(t, err, stations.ErrSignalingStreamExists)

	// LoginSession / ClientAttached helpers.
	assert.False(t, stream.ClientAttached())
	stream.SetLoginSession("login-42")
	assert.Equal(t, "login-42", stream.LoginSession())

	_, err = svc.AttachClient("sess-1")
	require.NoError(t, err)
	assert.True(t, stream.ClientAttached())

	// Sessions & FindByOwner.
	assert.Len(t, svc.Sessions(), 1)
	found, ok := svc.FindByOwner(42)
	require.True(t, ok)
	assert.Equal(t, "sess-1", found.SessionID)

	_, ok = svc.FindByOwner(999)
	assert.False(t, ok)

	// Nil message sent to ClientToStationCh is skipped by forwardToStation without blocking.
	stream.ClientToStationCh <- nil

	require.NoError(t, svc.RouteToStation(ctx, &stations.WebRTCSignalingMessage{SessionID: "sess-1", MessageType: stations.WebRTCSignalingMessageTypeOffer}))

	select {
	case msg := <-conn.StationOutputCh:
		assert.Equal(t, "st-1", msg.StationName)
		assert.Equal(t, stations.WebRTCSignalingMessageTypeOffer, msg.MessageType)
	case <-time.After(time.Second):
		t.Fatal("expected forwarded message")
	}

	// Route with canceled context returns ctx.Err() when channel is full.
	for range cap(stream.StationToClientCh) {
		require.NoError(t, svc.RouteToClient(ctx, &stations.WebRTCSignalingMessage{SessionID: "sess-1"}))
	}

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()

	err = svc.RouteToClient(canceledCtx, &stations.WebRTCSignalingMessage{SessionID: "sess-1"})
	require.ErrorIs(t, err, context.Canceled)

	// UnregisterStation stops bus and closes streams.
	svc.UnregisterStation(ctx, "st-1")
	assert.Equal(t, int32(1), bus.unsub.Load())
	assert.True(t, stream.IsClosed())
	assert.Empty(t, svc.Sessions())
}
