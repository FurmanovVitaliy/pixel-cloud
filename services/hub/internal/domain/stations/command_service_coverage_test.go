package stations_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubCommandBus struct {
	sendCalls atomic.Int32
	sendFn    func(ctx context.Context, stationID string, cmd *stations.CommandMessage) (*stations.CommandResponse, error)
	subFn     func(ctx context.Context, stationID string, handler func(context.Context, *stations.CommandMessage) (*stations.CommandResponse, error)) func()
}

func (b *stubCommandBus) SendCommand(ctx context.Context, stationID string, cmd *stations.CommandMessage) (*stations.CommandResponse, error) {
	b.sendCalls.Add(1)

	if b.sendFn != nil {
		return b.sendFn(ctx, stationID, cmd)
	}

	return &stations.CommandResponse{ID: cmd.ID, Status: stations.CommandStatusCompleted}, nil
}

func (b *stubCommandBus) SubscribeStation(ctx context.Context, stationID string, handler func(context.Context, *stations.CommandMessage) (*stations.CommandResponse, error)) func() {
	if b.subFn != nil {
		return b.subFn(ctx, stationID, handler)
	}

	return func() {}
}

func TestCommandService_IntrospectionAndChannelLifecycle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, time.Second, 1)

	assert.Empty(t, svc.StationAddress("missing"))
	_, ok := svc.StationGeo("missing")
	assert.False(t, ok)
	assert.Empty(t, svc.DetachedAt(""))
	require.ErrorIs(t, svc.SetStationCommandChannel(ctx, "missing", make(chan *stations.CommandMessage)), stations.ErrStationNotFound)
	_, cleared := svc.ClearStationCommandChannel("missing", make(chan *stations.CommandMessage))
	assert.False(t, cleared)
	assert.False(t, svc.UnregisterIfStillDetached(ctx, "missing", 1))

	var (
		oldBusStopped, newBusStopped atomic.Int32
		busDelivered                 atomic.Int32
		subscribedHandler            func(context.Context, *stations.CommandMessage) (*stations.CommandResponse, error)
	)

	bus := &stubCommandBus{
		subFn: func(_ context.Context, _ string, h func(context.Context, *stations.CommandMessage) (*stations.CommandResponse, error)) func() {
			subscribedHandler = h
			n := busDelivered.Add(1)

			return func() {
				if n == 1 {
					oldBusStopped.Add(1)
				} else {
					newBusStopped.Add(1)
				}
			}
		},
	}
	svc.WithCommandBus(bus)

	require.NoError(t, svc.RegisterStation(ctx, stations.Station{
		ID:      "st-1",
		Address: "10.0.0.1",
		Geo:     stations.Geo{City: "Amsterdam"},
		Health:  stations.Health{Versions: map[string]string{"node": "1.0"}},
	}))

	assert.Equal(t, "10.0.0.1", svc.StationAddress("st-1"))
	geo, ok := svc.StationGeo("st-1")
	require.True(t, ok)
	assert.Equal(t, "Amsterdam", geo.City)

	// Before channel is set, station is detached at generation 0.
	assert.Equal(t, map[string]uint64{"st-1": 0}, svc.DetachedAt("10.0.0.1"))
	assert.Empty(t, svc.DetachedAt("10.0.0.2"))

	// SendCommand on a detached local station with a bus must forward to the bus.
	resp, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{CommandType: stations.CommandTypeRecalculateResources})
	require.NoError(t, err)
	assert.Equal(t, stations.CommandStatusCompleted, resp.Status)
	assert.Equal(t, int32(1), bus.sendCalls.Load())

	// Attach channel 1, then replace with channel 2: old stopBus must be called.
	ch1 := make(chan *stations.CommandMessage, 1)
	require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", ch1))
	assert.Empty(t, svc.DetachedAt("10.0.0.1"))

	list := svc.Stations()
	require.Len(t, list, 1)
	assert.True(t, list[0].Connected)
	assert.Equal(t, "10.0.0.1", list[0].Address)

	// Mismatched channel clear must be a no-op.
	otherCh := make(chan *stations.CommandMessage, 1)
	_, cleared = svc.ClearStationCommandChannel("st-1", otherCh)
	assert.False(t, cleared)

	ch2 := make(chan *stations.CommandMessage, 1)
	require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", ch2))
	assert.Equal(t, int32(1), oldBusStopped.Load())

	// While connected, UnregisterIfStillDetached returns false.
	assert.False(t, svc.UnregisterIfStillDetached(ctx, "st-1", 2))

	// Bus handler invokes sendLocalCommand; send a command via subscribedHandler and answer it.
	go func() {
		cmd := <-ch2
		_ = svc.HandleCommandResponse(ctx, "st-1", &stations.CommandResponse{
			ID:     cmd.ID,
			Status: stations.CommandStatusCompleted,
		})
	}()

	resp, err = subscribedHandler(ctx, &stations.CommandMessage{CommandType: stations.CommandTypeRecalculateResources})
	require.NoError(t, err)
	assert.Equal(t, stations.CommandStatusCompleted, resp.Status)

	// Clear ch2 stops bus 2 and detaches at generation 2.
	gen, cleared := svc.ClearStationCommandChannel("st-1", ch2)
	require.True(t, cleared)
	assert.Equal(t, uint64(2), gen)
	assert.Equal(t, int32(1), newBusStopped.Load())

	// Wrong generation does not unregister; matching generation does.
	assert.False(t, svc.UnregisterIfStillDetached(ctx, "st-1", 1))
	assert.True(t, svc.UnregisterIfStillDetached(ctx, "st-1", 2))
	assert.False(t, svc.HasStation("st-1"))
}

func TestCommandService_HandleCommandResponseAndUnregister(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 200*time.Millisecond, 0)

	// Missing ID, unknown command.
	require.ErrorIs(t, svc.HandleCommandResponse(ctx, "st-1", &stations.CommandResponse{}), stations.ErrMissingCommandID)
	require.ErrorIs(t, svc.HandleCommandResponse(ctx, "st-1", &stations.CommandResponse{ID: "nope"}), stations.ErrCommandNotFound)

	require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "st-1"}))
	require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "st-2"}))

	ch1 := make(chan *stations.CommandMessage, 4)
	ch2 := make(chan *stations.CommandMessage, 4)

	require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", ch1))
	require.NoError(t, svc.SetStationCommandChannel(ctx, "st-2", ch2))

	// Station mismatch + TimedOut status.
	errCh := make(chan error, 1)

	go func() {
		_, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-timeout", CommandType: stations.CommandTypeStartPlaySession})
		errCh <- err
	}()

	<-ch1
	require.ErrorIs(t, svc.HandleCommandResponse(ctx, "st-2", &stations.CommandResponse{ID: "c-timeout"}), stations.ErrStationMismatch)
	require.NoError(t, svc.HandleCommandResponse(ctx, "st-1", &stations.CommandResponse{
		ID:           "c-timeout",
		Status:       stations.CommandStatusTimedOut,
		ErrorCode:    "TIMED_OUT",
		ErrorMessage: "station timed out",
	}))

	err := <-errCh

	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "TIMED_OUT", appErr.Code)

	// Unknown status delivers response.
	respCh := make(chan *stations.CommandResponse, 1)

	go func() {
		r, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-unknown", CommandType: stations.CommandTypeStartPlaySession})
		if err == nil {
			respCh <- r
		}
	}()

	<-ch1
	require.NoError(t, svc.HandleCommandResponse(ctx, "st-1", &stations.CommandResponse{
		ID:     "c-unknown",
		Status: stations.CommandStatusPending,
	}))
	assert.Equal(t, stations.CommandStatusPending, (<-respCh).Status)

	// UnregisterStation cancels pending commands of st-1 while leaving st-2 intact.
	go func() {
		_, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-cancel", Timeout: 5 * time.Second})
		errCh <- err
	}()

	<-ch1
	svc.UnregisterStation(ctx, "st-1")
	require.ErrorIs(t, <-errCh, stations.ErrCommandTimeout)
	assert.True(t, svc.HasStation("st-2"))
}

func TestCommandService_SendRetryTimeoutAndBusy(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	t.Run("busy channel retries once and then succeeds when drained", func(t *testing.T) {
		t.Parallel()

		svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 5*time.Second, 1)
		require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "st-1"}))

		unbuffered := make(chan *stations.CommandMessage)
		require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", unbuffered))

		go func() {
			time.Sleep(1100 * time.Millisecond)

			cmd := <-unbuffered
			_ = svc.HandleCommandResponse(ctx, "st-1", &stations.CommandResponse{
				ID:     cmd.ID,
				Status: stations.CommandStatusCompleted,
			})
		}()

		resp, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-retry-ok"})
		require.NoError(t, err)
		assert.Equal(t, stations.CommandStatusCompleted, resp.Status)
	})

	t.Run("busy channel exhausts retries and returns ErrStationBusy", func(t *testing.T) {
		t.Parallel()

		svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 5*time.Second, 0)
		require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "st-1"}))

		unbuffered := make(chan *stations.CommandMessage) // nobody reads -> full
		require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", unbuffered))

		_, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-busy"})
		require.ErrorIs(t, err, stations.ErrStationBusy)
	})

	t.Run("disconnect while channel is full returns ErrStationDisconnected", func(t *testing.T) {
		t.Parallel()

		svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 5*time.Second, 1)
		require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "st-1"}))

		unbuffered := make(chan *stations.CommandMessage)
		require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", unbuffered))

		errCh := make(chan error, 1)

		go func() {
			_, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-disc"})
			errCh <- err
		}()

		time.Sleep(30 * time.Millisecond)
		svc.ClearStationCommandChannel("st-1", unbuffered)
		require.ErrorIs(t, <-errCh, stations.ErrStationDisconnected)
	})

	t.Run("context already expired before send returns ErrCommandTimeout", func(t *testing.T) {
		t.Parallel()

		svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 5*time.Second, 1)
		require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "st-1"}))

		unbuffered := make(chan *stations.CommandMessage)
		require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", unbuffered))

		expiredCtx, cancel := context.WithCancel(ctx)
		cancel()

		_, err := svc.SendCommand(expiredCtx, "st-1", &stations.CommandMessage{ID: "c-exp"})
		require.ErrorIs(t, err, stations.ErrCommandTimeout)
	})

	t.Run("timeout while waiting on full channel returns ErrCommandTimeout", func(t *testing.T) {
		t.Parallel()

		svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 50*time.Millisecond, 1)
		require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "st-1"}))

		unbuffered := make(chan *stations.CommandMessage)
		require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", unbuffered))

		_, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-full-to"})
		require.ErrorIs(t, err, stations.ErrCommandTimeout)
	})

	t.Run("timeout waiting for answer and during retry backoff", func(t *testing.T) {
		t.Parallel()

		svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 80*time.Millisecond, 2)
		require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "st-1"}))

		ch := make(chan *stations.CommandMessage, 2)
		require.NoError(t, svc.SetStationCommandChannel(ctx, "st-1", ch))

		// Timeout waiting for any answer.
		_, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-no-ans"})
		require.ErrorIs(t, err, stations.ErrCommandTimeout)
		<-ch

		// Late responses after timeout must return ErrCommandTimeout / ErrResponseAfterTimeout.
		// Verify timeout during retry backoff (1s backoff > 80ms timeout).
		errCh := make(chan error, 1)

		go func() {
			_, err := svc.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "c-backoff-to", MaxRetries: 2})
			errCh <- err
		}()

		<-ch
		require.NoError(t, svc.HandleCommandResponse(ctx, "st-1", &stations.CommandResponse{
			ID:     "c-backoff-to",
			Status: stations.CommandStatusFailed,
		}))
		require.ErrorIs(t, <-errCh, stations.ErrCommandTimeout)
	})

	t.Run("SendCommand without bus on unknown station returns ErrStationNotFound", func(t *testing.T) {
		t.Parallel()

		svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, time.Second, 1)
		_, err := svc.SendCommand(ctx, "missing", &stations.CommandMessage{})
		require.ErrorIs(t, err, stations.ErrStationNotFound)
		assert.ErrorIs(t, err, stations.ErrStationNotFound)
	})
}
