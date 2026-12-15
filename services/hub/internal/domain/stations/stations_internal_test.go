package stations

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCommandService_LateResponsesAndBlockedChannel(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	svc := NewCommandService(slog.New(slog.DiscardHandler), nil, time.Second, 0)
	expiredCtx, cancel := context.WithCancel(ctx)
	cancel()

	svc.pendingCommands.Store("c-exp", &PendingCommand{
		ID:          "c-exp",
		StationName: "st-1",
		ResponseCh:  make(chan *CommandResponse),
		ErrCh:       make(chan error),
		Ctx:         expiredCtx,
	})

	require.ErrorIs(t, svc.HandleCommandResponse(ctx, "st-1", &CommandResponse{
		ID:     "c-exp",
		Status: CommandStatusCompleted,
	}), ErrCommandTimeout)
	require.ErrorIs(t, svc.HandleCommandResponse(ctx, "st-1", &CommandResponse{
		ID:     "c-exp",
		Status: CommandStatusFailed,
	}), ErrCommandTimeout)
	require.ErrorIs(t, svc.HandleCommandResponse(ctx, "st-1", &CommandResponse{
		ID:     "c-exp",
		Status: CommandStatusTimedOut,
	}), ErrCommandTimeout)
	require.ErrorIs(t, svc.HandleCommandResponse(ctx, "st-1", &CommandResponse{
		ID:     "c-exp",
		Status: CommandStatusPending,
	}), ErrResponseAfterTimeout)

	// Non-expired pending command with full ResponseCh hits ErrResponseChannelBlocked on unknown status.
	svc.pendingCommands.Store("c-full", &PendingCommand{
		ID:          "c-full",
		StationName: "st-1",
		ResponseCh:  make(chan *CommandResponse),
		ErrCh:       make(chan error),
		Ctx:         ctx,
	})
	require.ErrorIs(t, svc.HandleCommandResponse(ctx, "st-1", &CommandResponse{
		ID:     "c-full",
		Status: CommandStatusPending,
	}), ErrResponseChannelBlocked)
}

func TestSignaling_DrainClosedExpiryAndForwardCancel(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	ch := make(chan *WebRTCSignalingMessage)
	close(ch)
	drain(ch) // closed channel must return immediately

	// idleTimeout <= 0 skips arming expiry; DetachClient with >0 arms and replaces expiry.
	svcNoExp := NewSignalingService(slog.New(slog.DiscardHandler), 0)
	require.NoError(t, svcNoExp.RegisterStation(ctx, "st-1"))
	_, err := svcNoExp.CreateSession(ctx, "s-noexp", "st-1", 1, "g1")
	require.NoError(t, err)
	svcNoExp.DetachClient("s-noexp")
	require.NoError(t, svcNoExp.CloseSession(ctx, "s-noexp"))

	// DetachClient twice replaces existing timer.
	svcExp := NewSignalingService(slog.New(slog.DiscardHandler), time.Minute)
	require.NoError(t, svcExp.RegisterStation(ctx, "st-1"))
	stream, err := svcExp.CreateSession(ctx, "s-exp", "st-1", 1, "g1")
	require.NoError(t, err)
	svcExp.DetachClient("s-exp")
	svcExp.DetachClient("s-exp")

	// route returns ErrStreamClosed when stream.Ctx is canceled while output channel is full.
	for range cap(stream.StationToClientCh) {
		require.NoError(t, svcExp.RouteToClient(ctx, &WebRTCSignalingMessage{SessionID: "s-exp"}))
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- svcExp.RouteToClient(ctx, &WebRTCSignalingMessage{SessionID: "s-exp"})
	}()

	time.Sleep(20 * time.Millisecond)
	stream.Cancel()
	require.ErrorIs(t, <-errCh, ErrStreamClosed)
	svcExp.UnregisterStation(ctx, "st-1")

	// forwardToStation exits on stream.Ctx.Done() and conn.Ctx.Done() even when StationOutputCh is full.
	connCtx, connCancel := context.WithCancel(ctx)
	conn := &StationSignalingConnection{
		StationName:     "st-1",
		StationOutputCh: make(chan *WebRTCSignalingMessage), // unbuffered, nobody reads
		Ctx:             connCtx,
	}
	sCtx, sCancel := context.WithCancel(ctx)
	st1 := &SignalingStream{Ctx: sCtx}

	in1 := make(chan *WebRTCSignalingMessage, 1)
	in1 <- &WebRTCSignalingMessage{}

	conn.forwarders.Add(1)
	go forwardToStation(conn, st1, in1)

	time.Sleep(15 * time.Millisecond)
	sCancel()
	conn.forwarders.Wait()

	st2 := &SignalingStream{Ctx: ctx}

	in2 := make(chan *WebRTCSignalingMessage, 1)
	in2 <- &WebRTCSignalingMessage{}

	conn.forwarders.Add(1)
	go forwardToStation(conn, st2, in2)

	time.Sleep(15 * time.Millisecond)
	connCancel()
	conn.forwarders.Wait()

	// forwardToStation exits cleanly when clientCh is closed.
	in3 := make(chan *WebRTCSignalingMessage)
	close(in3)

	conn3 := &StationSignalingConnection{
		StationName:     "st-3",
		StationOutputCh: make(chan *WebRTCSignalingMessage),
		Ctx:             ctx,
	}

	conn3.forwarders.Add(1)
	go forwardToStation(conn3, &SignalingStream{Ctx: ctx}, in3)

	conn3.forwarders.Wait()
}
