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

type seqIDs struct{ n atomic.Int64 }

func (s *seqIDs) GenerateID() string { return "id-" + string(rune('a'+s.n.Add(1))) }

// failingStation answers every command it reads with FAILED and counts them.
func failingStation(t *testing.T, svc *stations.CommandService) *atomic.Int32 {
	t.Helper()

	ctx := context.Background()
	require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "station-1"}))

	ch := make(chan *stations.CommandMessage, 10)
	require.NoError(t, svc.SetStationCommandChannel(ctx, "station-1", ch))

	var received atomic.Int32

	go func() {
		for cmd := range ch {
			received.Add(1)

			_ = svc.HandleCommandResponse(ctx, "station-1", &stations.CommandResponse{
				ID: cmd.ID, Status: stations.CommandStatusFailed, ErrorMessage: "no free game slots",
			})
		}
	}()

	t.Cleanup(func() { close(ch) })

	return &received
}

func createCommand(retries int32) stations.CommandMessage {
	return stations.NewCommandBuilder[stations.CreatePlaySessionPayload](stations.CommandTypeCreatePlaySession).
		WithRetries(retries).
		Build(stations.CreatePlaySessionPayload{SessionID: "session-1", Username: "alice", GameID: "game-1"})
}

func TestSendCommand_DoesNotResendFailedCommandWithoutRetries(t *testing.T) {
	t.Parallel()

	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 3*time.Second, 3)
	received := failingStation(t, svc)

	cmd := createCommand(0)
	_, err := svc.SendCommand(context.Background(), "station-1", &cmd)

	require.Error(t, err)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, int32(1), received.Load(), "a delivered session command must not be sent again")
}

func TestSendCommand_ResendsFailedCommandWithRetries(t *testing.T) {
	t.Parallel()

	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 5*time.Second, 3)
	received := failingStation(t, svc)

	cmd := createCommand(1)
	_, err := svc.SendCommand(context.Background(), "station-1", &cmd)

	require.Error(t, err)
	assert.Equal(t, int32(2), received.Load())
}

func TestSendCommand_FailsFastWhenStationDisconnects(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 5*time.Second, 3)
	require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "station-1"}))

	ch := make(chan *stations.CommandMessage, 10) // nobody reads: the station never answers
	require.NoError(t, svc.SetStationCommandChannel(ctx, "station-1", ch))

	result := make(chan error, 1)

	go func() {
		cmd := createCommand(0)

		_, err := svc.SendCommand(ctx, "station-1", &cmd)
		result <- err
	}()

	require.Eventually(t, func() bool { return len(ch) == 1 }, time.Second, time.Millisecond)

	svc.ClearStationCommandChannel("station-1", ch)

	select {
	case err := <-result:
		require.ErrorIs(t, err, stations.ErrStationDisconnected)
	case <-time.After(time.Second):
		t.Fatal("a command to a disconnected station waited for its timeout")
	}
}

func TestSendCommand_AfterDisconnectFails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, time.Second, 3)
	require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "station-1"}))

	ch := make(chan *stations.CommandMessage, 10)
	require.NoError(t, svc.SetStationCommandChannel(ctx, "station-1", ch))
	svc.ClearStationCommandChannel("station-1", ch)

	cmd := createCommand(0)
	_, err := svc.SendCommand(ctx, "station-1", &cmd)

	require.ErrorIs(t, err, stations.ErrInvalidStationConnection)
	assert.Empty(t, ch)
}

func TestClearStationCommandChannel_KeepsNewerChannel(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, time.Second, 3)
	require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "station-1"}))

	old := make(chan *stations.CommandMessage, 10)
	require.NoError(t, svc.SetStationCommandChannel(ctx, "station-1", old))

	current := make(chan *stations.CommandMessage, 10)
	require.NoError(t, svc.SetStationCommandChannel(ctx, "station-1", current))

	// The stream that owned the old channel ends after the station reconnected.
	svc.ClearStationCommandChannel("station-1", old)

	go func() {
		cmd := <-current
		_ = svc.HandleCommandResponse(ctx, "station-1", &stations.CommandResponse{ID: cmd.ID, Status: stations.CommandStatusCompleted})
	}()

	cmd := createCommand(0)
	_, err := svc.SendCommand(ctx, "station-1", &cmd)
	require.NoError(t, err)
}

func TestSetStationCommandChannel_IsSafeWithConcurrentSends(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 50*time.Millisecond, 0)
	require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "station-1"}))
	require.NoError(t, svc.SetStationCommandChannel(ctx, "station-1", make(chan *stations.CommandMessage, 100)))

	done := make(chan struct{})
	go func() {
		defer close(done)

		for range 20 {
			cmd := createCommand(0)
			_, _ = svc.SendCommand(ctx, "station-1", &cmd)
		}
	}()

	for range 20 {
		ch := make(chan *stations.CommandMessage, 100)
		require.NoError(t, svc.SetStationCommandChannel(ctx, "station-1", ch))
		svc.ClearStationCommandChannel("station-1", ch)
	}

	<-done
}

func TestSendCommand_DoesNotDeliverWithCancelledContext(t *testing.T) {
	t.Parallel()

	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, time.Second, 3)
	require.NoError(t, svc.RegisterStation(context.Background(), stations.Station{ID: "station-1"}))

	ch := make(chan *stations.CommandMessage, 100)
	require.NoError(t, svc.SetStationCommandChannel(context.Background(), "station-1", ch))

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the caller has already given up

	for range 20 {
		cmd := createCommand(0)
		_, err := svc.SendCommand(ctx, "station-1", &cmd)
		require.Error(t, err)
	}

	assert.Empty(t, ch, "a command nobody waits for must not reach the station")
}

// A station's name is honored only from the address it registered from.
func TestStationAt(t *testing.T) {
	t.Parallel()

	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, time.Second, 0)
	require.NoError(t, svc.RegisterStation(context.Background(), stations.Station{ID: "station-1", Address: "192.0.2.2"}))
	require.NoError(t, svc.RegisterStation(context.Background(), stations.Station{ID: "station-2"}))

	assert.True(t, svc.StationAt("station-1", "192.0.2.2"))
	assert.False(t, svc.StationAt("station-1", "192.0.2.3"), "another peer")
	assert.False(t, svc.StationAt("station-1", ""), "a caller without an address")
	assert.False(t, svc.StationAt("station-3", "192.0.2.2"), "an unknown station")
	assert.False(t, svc.StationAt("station-2", ""), "a station registered without an address is at none")
}

// A command built without a wait of its own waits the service's, not a constant of the builder,
// and carries it to the station: the hub's command timeout is the one setting for both.
func TestSendCommand_WithoutItsOwnTimeoutWaitsTheServices(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc := stations.NewCommandService(slog.New(slog.DiscardHandler), &seqIDs{}, 50*time.Millisecond, 0)
	require.NoError(t, svc.RegisterStation(ctx, stations.Station{ID: "station-1"}))

	ch := make(chan *stations.CommandMessage, 10) // nobody reads: the station never answers
	require.NoError(t, svc.SetStationCommandChannel(ctx, "station-1", ch))

	cmd := stations.NewCommandBuilder[stations.SessionCommandPayload](stations.CommandTypePausePlaySession).
		WithRetries(0).
		Build(stations.SessionCommandPayload{SessionID: "sess-1"})

	start := time.Now()
	_, err := svc.SendCommand(ctx, "station-1", &cmd)

	require.ErrorIs(t, err, stations.ErrCommandTimeout)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, 50*time.Millisecond, cmd.Timeout)
	assert.Equal(t, 50*time.Millisecond, (<-ch).Timeout, "the station is told the same wait")
}
