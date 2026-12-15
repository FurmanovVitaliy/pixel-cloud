package stations_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSignaling(t *testing.T, idleTimeout time.Duration) *stations.SignalingService {
	t.Helper()

	svc := stations.NewSignalingService(slog.New(slog.DiscardHandler), idleTimeout)
	require.NoError(t, svc.RegisterStation(context.Background(), "station-1"))
	t.Cleanup(func() { svc.UnregisterStation(context.Background(), "station-1") })

	return svc
}

func stationMessage() *stations.WebRTCSignalingMessage {
	return &stations.WebRTCSignalingMessage{SessionID: "session-1", MessageType: stations.WebRTCSignalingMessageType("MESSAGE_TYPE_OFFER")}
}

func sessionGone(svc *stations.SignalingService) func() bool {
	return func() bool {
		_, err := svc.GetSession("session-1")
		return errors.Is(err, stations.ErrSignalingStreamNotFound)
	}
}

func TestCreateSession_OutlivesCreatingContext(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	stream, err := svc.CreateSession(ctx, "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)
	cancel() // BindPlayer has answered the player

	for i := range 20 {
		require.NoError(t, svc.RouteToClient(context.Background(), stationMessage()), "message %d", i)
		<-stream.StationToClientCh
	}
}

func TestCreateSession_ExpiresWithoutClient(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, 50*time.Millisecond)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)

	require.Eventually(t, sessionGone(svc), 2*time.Second, 5*time.Millisecond)
}

func TestAttachClient_RejectsSecondClient(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)

	_, err = svc.AttachClient("session-1")
	require.NoError(t, err)
	_, err = svc.AttachClient("session-1")
	assert.ErrorIs(t, err, stations.ErrClientAlreadyAttached, "got %v", err)
}

func TestAttachClient_SucceedsAfterDetach(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)

	_, err = svc.AttachClient("session-1")
	require.NoError(t, err)
	require.NoError(t, svc.DetachClient("session-1"))
	_, err = svc.AttachClient("session-1")
	require.NoError(t, err)
}

func TestAttachClient_CancelsExpiry(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, 50*time.Millisecond)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)

	_, err = svc.AttachClient("session-1")
	require.NoError(t, err)

	time.Sleep(200 * time.Millisecond)

	_, err = svc.GetSession("session-1")
	require.NoError(t, err, "a session with a client must not expire")
}

func TestDetachClient_ClosesSessionAfterIdleTimeout(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, 50*time.Millisecond)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)
	_, err = svc.AttachClient("session-1")
	require.NoError(t, err)

	require.NoError(t, svc.DetachClient("session-1"))

	require.Eventually(t, sessionGone(svc), 2*time.Second, 5*time.Millisecond)
}

func TestCloseSession_IsSafeWhileMessagesAreRouted(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)

	done := make(chan struct{})
	go func() {
		defer close(done)

		for range 200 {
			// Errors are expected once the session is closed; a panic is not.
			_ = svc.RouteToClient(context.Background(), stationMessage())
			_ = svc.RouteToStation(context.Background(), stationMessage())
		}
	}()

	time.Sleep(time.Millisecond)
	require.NoError(t, svc.CloseSession(context.Background(), "session-1"))
	<-done
}

func TestCloseSession_StopsExpiryOfClosedSession(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, 50*time.Millisecond)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)
	require.NoError(t, svc.CloseSession(context.Background(), "session-1"))

	// A new session under the same id must not be closed by the old timer.
	_, err = svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)
	_, err = svc.AttachClient("session-1")
	require.NoError(t, err)

	time.Sleep(150 * time.Millisecond)

	_, err = svc.GetSession("session-1")
	require.NoError(t, err)
}

func TestAttachClient_RejectsClosingSession(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	stream, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)

	// Closed, but not yet removed from the maps.
	stream.SafeClose()

	_, err = svc.AttachClient("session-1")
	assert.ErrorIs(t, err, stations.ErrSignalingStreamNotFound, "got %v", err)
}

func TestRoute_RejectsClosingSession(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	stream, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)

	// Closed, but not yet removed from the maps: its channels are gone.
	stream.SafeClose()

	require.ErrorIs(t, svc.RouteToClient(context.Background(), stationMessage()), stations.ErrStreamClosed)
	assert.ErrorIs(t, svc.RouteToStation(context.Background(), stationMessage()), stations.ErrStreamClosed)
}

func TestDropQueuedMessages_EmptiesBothChannels(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	stream, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)
	require.NoError(t, svc.RouteToClient(context.Background(), stationMessage()))

	require.NoError(t, svc.DropQueuedMessages("session-1"))

	assert.Empty(t, stream.StationToClientCh)
	assert.Empty(t, stream.ClientToStationCh)
}

func TestRouteToStation_DeliversBurstInOrderWithoutDelay(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)
	conn, err := svc.GetStationConnection("station-1")
	require.NoError(t, err)

	const n = 50
	for i := range n {
		msg := stationMessage()
		msg.IceCandidate = &stations.IceCandidate{SDPMLineIndex: int32(i)}
		require.NoError(t, svc.RouteToStation(context.Background(), msg))
	}

	deadline := time.After(time.Second)

	for i := range n {
		select {
		case msg := <-conn.StationOutputCh:
			assert.Equal(t, "station-1", msg.StationName)
			assert.Equal(t, int32(i), msg.IceCandidate.SDPMLineIndex, "message %d out of order", i)
		case <-deadline:
			t.Fatalf("only %d of %d messages reached the station", i, n)
		}
	}
}

func TestRouteToStation_ReportsBackpressureInsteadOfDropping(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	_, err := svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.NoError(t, err)
	conn, err := svc.GetStationConnection("station-1")
	require.NoError(t, err)

	// Nobody reads the station's output: once every buffer is full, routing must fail.
	accepted := 0

	var routeErr error
	for range 300 {
		if routeErr = svc.RouteToStation(context.Background(), stationMessage()); routeErr != nil {
			break
		}

		accepted++
	}

	require.ErrorIs(t, routeErr, stations.ErrSignalingTimeout)

	// Every accepted message still reaches the station.
	for i := range accepted {
		select {
		case <-conn.StationOutputCh:
		case <-time.After(time.Second):
			t.Fatalf("accepted %d messages, the station got %d", accepted, i)
		}
	}
}

func TestUnregisterStation_IsSafeWhileSessionsAreCreated(t *testing.T) {
	t.Parallel()

	svc := stations.NewSignalingService(slog.New(slog.DiscardHandler), time.Hour)
	require.NoError(t, svc.RegisterStation(context.Background(), "station-1"))

	done := make(chan struct{})
	go func() {
		defer close(done)

		for i := range 200 {
			// Errors are expected once the station is gone; a panic is not.
			_, _ = svc.CreateSession(context.Background(), fmt.Sprintf("session-%d", i), "station-1", 1, "game-1")
		}
	}()

	time.Sleep(time.Millisecond)
	svc.UnregisterStation(context.Background(), "station-1")
	<-done
}

// A session asked for while its station is being unregistered (its connection canceled, not yet
// gone) is refused, and nothing of it is left. The race above reaches this only by chance.
func TestCreateSession_RefusedWhileTheStationIsUnregistered(t *testing.T) {
	t.Parallel()

	svc := stations.NewSignalingService(slog.New(slog.DiscardHandler), time.Hour)
	require.NoError(t, svc.RegisterStation(context.Background(), "station-1"))

	conn, err := svc.GetStationConnection("station-1")
	require.NoError(t, err)
	conn.Cancel()

	_, err = svc.CreateSession(context.Background(), "session-1", "station-1", 1, "game-1")
	require.ErrorIs(t, err, stations.ErrStationNotFound)

	_, err = svc.GetSession("session-1")
	require.ErrorIs(t, err, stations.ErrSignalingStreamNotFound)
}

// A closed session reports only the time a client was connected, with its host.
func TestCloseSession_ReportsConnectedTime(t *testing.T) {
	t.Parallel()
	svc := newSignaling(t, time.Hour)
	closed := make(chan stations.ClosedSession, 1)

	svc.OnClosed(func(c stations.ClosedSession) { closed <- c })

	stream, err := svc.CreateSession(context.Background(), "session-1", "station-1", 7, "game-1")
	require.NoError(t, err)
	stream.SetHost(9)
	time.Sleep(30 * time.Millisecond) // waiting for the player: not counted

	_, err = svc.AttachClient("session-1")
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)
	require.NoError(t, svc.DetachClient("session-1"))
	time.Sleep(30 * time.Millisecond) // paused: not counted

	_, err = svc.AttachClient("session-1")
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)
	require.NoError(t, svc.CloseSession(context.Background(), "session-1"))

	select {
	case c := <-closed:
		assert.Equal(t, int64(7), c.PlayerID)
		assert.Equal(t, int64(9), c.HostID)
		assert.Equal(t, "game-1", c.GameID)
		assert.GreaterOrEqual(t, c.Played, 40*time.Millisecond)
		assert.Less(t, c.Played, 75*time.Millisecond)
	case <-time.After(time.Second):
		t.Fatal("the closed session was not reported")
	}
}
