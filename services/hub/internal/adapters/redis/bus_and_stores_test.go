package redis_test

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	goredis "github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLibraryLinksStore(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	store := redis.NewLibraryLinksStore(client)

	// Empty state
	has, err := store.Has(ctx, "g1")
	require.NoError(t, err)
	assert.False(t, has)

	hasAny, err := store.HasAny(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, hasAny)

	_, ok, err := store.SourceID(ctx, "s1", "g1")
	require.NoError(t, err)
	assert.False(t, ok)

	n, err := store.Count(ctx, "s1")
	require.NoError(t, err)
	assert.Zero(t, n)

	dropped, err := store.Drop(ctx, "s1")
	require.NoError(t, err)
	assert.Zero(t, dropped)

	// Set games
	require.NoError(t, store.Set(ctx, "s1", []library.StationGame{
		{GameID: "g1", SourceID: "src1"},
		{GameID: "g2", SourceID: "src2"},
	}, false))

	has, err = store.Has(ctx, "g1")
	require.NoError(t, err)
	assert.True(t, has)

	hasAny, err = store.HasAny(ctx, []string{"g1", "g2", "g3"})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"g1": true, "g2": true}, hasAny)

	sts, err := store.Stations(ctx, "g1")
	require.NoError(t, err)
	assert.Equal(t, []string{"s1"}, sts)

	src, ok, err := store.SourceID(ctx, "s1", "g1")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "src1", src)

	n, err = store.Count(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	// keepUnreported = true keeps g1 and adds g3
	require.NoError(t, store.Set(ctx, "s1", []library.StationGame{{GameID: "g3", SourceID: "src3"}}, true))
	n, err = store.Count(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, 3, n)

	// keepUnreported = false replaces all
	require.NoError(t, store.Set(ctx, "s1", []library.StationGame{{GameID: "g1", SourceID: "src1-new"}}, false))
	n, err = store.Count(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	has, err = store.Has(ctx, "g2")
	require.NoError(t, err)
	assert.False(t, has)

	// Drop removes everything
	dropped, err = store.Drop(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, 1, dropped)

	has, err = store.Has(ctx, "g1")
	require.NoError(t, err)
	assert.False(t, has)
}

func TestDistributedLock(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	locker := redis.NewDistributedLock(client)

	unlock, err := locker.Lock(ctx, "player:1")
	require.NoError(t, err)

	// Second caller blocks until ctx expires
	waitCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()

	_, err = locker.Lock(waitCtx, "player:1")
	require.ErrorIs(t, err, context.DeadlineExceeded)

	// After unlock, another caller acquires it
	unlock()

	unlock2, err := locker.Lock(ctx, "player:1")
	require.NoError(t, err)
	unlock2()
}

func TestSavesGrantsStore(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	store := redis.NewSavesGrantsStore(client)

	granted, err := store.Granted(ctx, "user_1", "s1")
	require.NoError(t, err)
	assert.False(t, granted)

	before, err := store.Grant(ctx, "user_1", "s1", time.Minute)
	require.NoError(t, err)
	assert.True(t, before.IsZero())

	granted, err = store.Granted(ctx, "user_1", "s1")
	require.NoError(t, err)
	assert.True(t, granted)

	// Grant again returns previous expiry; Undo restores it
	prev, err := store.Grant(ctx, "user_1", "s1", 2*time.Minute)
	require.NoError(t, err)
	assert.False(t, prev.IsZero())

	require.NoError(t, store.Undo(ctx, "user_1", "s1", prev))
	granted, err = store.Granted(ctx, "user_1", "s1")
	require.NoError(t, err)
	assert.True(t, granted)

	// Undo with zero removes the grant
	require.NoError(t, store.Undo(ctx, "user_1", "s1", time.Time{}))
	granted, err = store.Granted(ctx, "user_1", "s1")
	require.NoError(t, err)
	assert.False(t, granted)

	// Corrupt grant value is treated as not granted
	require.NoError(t, client.Set(ctx, "saves:grant:user_1:bad", "not-a-number", time.Minute))
	granted, err = store.Granted(ctx, "user_1", "bad")
	require.NoError(t, err)
	assert.False(t, granted)

	// Revoke removes all grants
	_, err = store.Grant(ctx, "user_1", "s1", time.Minute)
	require.NoError(t, err)
	require.NoError(t, store.Revoke(ctx, "user_1"))
	granted, err = store.Granted(ctx, "user_1", "s1")
	require.NoError(t, err)
	assert.False(t, granted)

	// Forget prevents future grants and Undo restoration
	_, err = store.Grant(ctx, "user_1", "s1", time.Minute)
	require.NoError(t, err)
	require.NoError(t, store.Forget(ctx, "user_1"))

	forgotten, err := store.Forgotten(ctx, "user_1")
	require.NoError(t, err)
	assert.True(t, forgotten)

	b, err := store.Grant(ctx, "user_1", "s2", time.Minute)
	require.NoError(t, err)
	assert.True(t, b.IsZero())

	require.NoError(t, store.Undo(ctx, "user_1", "s1", time.Now().Add(time.Minute)))
	granted, err = store.Granted(ctx, "user_1", "s1")
	require.NoError(t, err)
	assert.False(t, granted)
}

func TestStationRegistry(t *testing.T) {
	t.Parallel()

	storage, client := newStorage(t)
	ctx := context.Background()
	reg := redis.NewStationRegistry(client, time.Minute)

	has, err := reg.HasOwner(ctx, "s1")
	require.NoError(t, err)
	assert.False(t, has)

	_, ok, err := reg.Owner(ctx, "s1")
	require.NoError(t, err)
	assert.False(t, ok)

	_, ok, err = reg.Address(ctx, "s1")
	require.NoError(t, err)
	assert.False(t, ok)

	det, err := reg.DetachedAt(ctx, "")
	require.NoError(t, err)
	assert.Nil(t, det)

	st := stations.Station{
		ID:          "s1",
		Address:     "10.0.0.2",
		ConnectedAt: time.Now(),
		Health:      stations.Health{Versions: map[string]string{"v": "1"}},
	}
	require.NoError(t, reg.Register(ctx, st, "hub-1"))

	has, err = reg.HasOwner(ctx, "s1")
	require.NoError(t, err)
	assert.True(t, has)

	owner, ok, err := reg.Owner(ctx, "s1")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "hub-1", owner)

	addr, ok, err := reg.Address(ctx, "s1")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "10.0.0.2", addr)

	require.NoError(t, reg.RenewLease(ctx, "s1", "hub-1"))
	require.NoError(t, reg.SetDetached(ctx, "s1", true, 3))

	det, err = reg.DetachedAt(ctx, "10.0.0.2")
	require.NoError(t, err)
	assert.Equal(t, map[string]uint64{"s1": 3}, det)

	require.NoError(t, reg.SetDetached(ctx, "s1", false, 4))
	det, err = reg.DetachedAt(ctx, "10.0.0.2")
	require.NoError(t, err)
	assert.Empty(t, det)

	require.NoError(t, reg.Unregister(ctx, "s1"))
	has, err = reg.HasOwner(ctx, "s1")
	require.NoError(t, err)
	assert.False(t, has)

	// DeleteMetadata also removes a station from its address index.
	require.NoError(t, reg.Register(ctx, stations.Station{ID: "s2", Address: "10.0.0.3", ConnectedAt: time.Now()}, "hub-1"))
	require.NoError(t, storage.DeleteMetadata(ctx, "s2"))

	// Stale station ID in address set without metadata hash is skipped.
	_, err = client.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		p.SAdd(ctx, "stations:by_address:10.0.0.9", "ghost-station")
		return nil
	})
	require.NoError(t, err)

	det, err = reg.DetachedAt(ctx, "10.0.0.9")
	require.NoError(t, err)
	assert.Empty(t, det)
}

func TestCommandBus(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	bus := redis.NewCommandBus(slog.New(slog.DiscardHandler), client)

	stop := bus.SubscribeStation(ctx, "s1", func(_ context.Context, cmd *stations.CommandMessage) (*stations.CommandResponse, error) {
		switch cmd.ID {
		case "not-found":
			return nil, stations.ErrStationNotFound
		case "disconnected":
			return nil, stations.ErrStationDisconnected
		case "timeout":
			return nil, stations.ErrCommandTimeout
		case "apperr":
			return nil, apperror.New("svc", "E-1", "boom")
		case "generic":
			return nil, errors.New("plain error")
		default:
			return &stations.CommandResponse{ID: cmd.ID, Status: stations.CommandStatusCompleted}, nil
		}
	})
	defer stop()

	// Invalid JSON on the bus is ignored without crashing
	require.NoError(t, client.Publish(ctx, "hub:cmd:station:s1", "{bad-json"))

	// CreatePlaySession payload
	resp, err := bus.SendCommand(ctx, "s1", &stations.CommandMessage{
		ID:          "c1",
		Timeout:     2 * time.Second,
		CommandType: stations.CommandTypeCreatePlaySession,
		Payload:     stations.CreatePlaySessionPayload{GameID: "g1", SessionID: "sess1"},
	})
	require.NoError(t, err)
	assert.Equal(t, stations.CommandStatusCompleted, resp.Status)

	// SessionCommand payload
	resp, err = bus.SendCommand(ctx, "s1", &stations.CommandMessage{
		ID:          "c2",
		CommandType: stations.CommandTypeStartPlaySession,
		Payload:     stations.SessionCommandPayload{SessionID: "sess1"},
	})
	require.NoError(t, err)
	assert.Equal(t, "c2", resp.ID)

	// RecalculateResources payload
	resp, err = bus.SendCommand(ctx, "s1", &stations.CommandMessage{
		ID:          "c3",
		Timeout:     2 * time.Second,
		CommandType: stations.CommandTypeRecalculateResources,
		Payload:     stations.RecalculateResourcesPayload{},
	})
	require.NoError(t, err)
	assert.Equal(t, "c3", resp.ID)

	// Error decoding
	_, err = bus.SendCommand(ctx, "s1", &stations.CommandMessage{ID: "not-found", Timeout: 2 * time.Second})
	require.ErrorIs(t, err, stations.ErrStationNotFound)

	_, err = bus.SendCommand(ctx, "s1", &stations.CommandMessage{ID: "disconnected", Timeout: 2 * time.Second})
	require.ErrorIs(t, err, stations.ErrStationDisconnected)

	_, err = bus.SendCommand(ctx, "s1", &stations.CommandMessage{ID: "timeout", Timeout: 2 * time.Second})
	require.ErrorIs(t, err, stations.ErrCommandTimeout)

	_, err = bus.SendCommand(ctx, "s1", &stations.CommandMessage{ID: "apperr", Timeout: 2 * time.Second})

	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "E-1", appErr.Code)

	_, err = bus.SendCommand(ctx, "s1", &stations.CommandMessage{ID: "generic", Timeout: 2 * time.Second})
	require.EqualError(t, err, "plain error")

	// Bad JSON reply returns unmarshal error.
	go func() {
		time.Sleep(20 * time.Millisecond)

		_ = client.Publish(ctx, "hub:cmd:reply:bad-reply", "{bad")
	}()

	_, err = bus.SendCommand(ctx, "nobody", &stations.CommandMessage{ID: "bad-reply", Timeout: time.Second})
	require.Error(t, err)

	// Context cancellation when nobody listens
	cancelCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()

	_, err = bus.SendCommand(cancelCtx, "nobody", &stations.CommandMessage{ID: "c4", Timeout: time.Second})
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestPlaySessionRouterAndSignalingBus(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	store := redis.NewPlaySessionStore(client)
	bus := redis.NewSignalingBus(slog.New(slog.DiscardHandler), client)

	var closedCount atomic.Int32

	router := redis.NewPlaySessionRouter(store, bus, 50*time.Millisecond, func(stations.ClosedSession) {
		closedCount.Add(1)
	})

	// Empty state
	_, err := router.GetSession(ctx, "missing")
	require.ErrorIs(t, err, stations.ErrSignalingStreamNotFound)

	_, ok, err := router.FindByOwner(ctx, 1)
	require.NoError(t, err)
	assert.False(t, ok)

	list, err := router.ListSessions(ctx)
	require.NoError(t, err)
	assert.Empty(t, list)

	// Create session with zero CreatedAt directly via store
	require.NoError(t, store.CreateSession(ctx, redis.PlaySessionRecord{
		SessionID:   "sess-zero",
		StationName: "s-other",
		OwnerID:     999,
		GameID:      "g1",
	}, time.Hour))

	// Stale owner key pointing to a missing session returns not found
	require.NoError(t, client.Set(ctx, "play:owner:888", "gone-session", 0))
	_, ok, err = router.FindByOwner(ctx, 888)
	require.NoError(t, err)
	assert.False(t, ok)

	// Stale session ID in active set is skipped by ListSessions
	_, err = client.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		p.SAdd(ctx, "play:sessions", "gone-session")
		return nil
	})
	require.NoError(t, err)

	// Create session
	require.NoError(t, router.CreateSession(ctx, "sess-1", "s1", 1, "g1", "login-1", 99))
	require.NoError(t, store.SetHost(ctx, "sess-1", 99))
	require.NoError(t, router.SetLoginSession(ctx, "sess-1", "login-2"))

	info, err := router.GetSession(ctx, "sess-1")
	require.NoError(t, err)
	assert.Equal(t, "login-2", info.LoginSession)

	found, ok, err := router.FindByOwner(ctx, 1)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "sess-1", found.SessionID)

	list, err = router.ListSessions(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 2)

	// Subscribe station on bus and attach client
	stationCh := make(chan *stations.WebRTCSignalingMessage, 10)

	stopStation := bus.SubscribeStation(ctx, "s1", stationCh)
	defer stopStation()

	stream, err := router.AttachClient(ctx, "sess-1")
	require.NoError(t, err)

	// Already attached
	_, err = router.AttachClient(ctx, "sess-1")
	require.ErrorIs(t, err, stations.ErrClientAlreadyAttached)

	// Invalid JSON on client channel is ignored
	require.NoError(t, client.Publish(ctx, "hub:sig:client:sess-1", "{bad"))

	// Route station -> client
	require.NoError(t, router.RouteToClient(ctx, &stations.WebRTCSignalingMessage{
		SessionID:   "sess-1",
		StationName: "s1",
		MessageType: stations.WebRTCSignalingMessageTypeOffer,
	}))

	gotClient := <-stream.StationToClientCh
	assert.Equal(t, stations.WebRTCSignalingMessageTypeOffer, gotClient.MessageType)

	// Route client -> station via RouteToStation and via ClientToStationCh
	require.NoError(t, router.RouteToStation(ctx, &stations.WebRTCSignalingMessage{
		SessionID:   "sess-1",
		MessageType: stations.WebRTCSignalingMessageTypeAnswer,
	}))

	gotSt := <-stationCh
	assert.Equal(t, stations.WebRTCSignalingMessageTypeAnswer, gotSt.MessageType)

	stream.ClientToStationCh <- &stations.WebRTCSignalingMessage{
		SessionID:   "sess-1",
		MessageType: stations.WebRTCSignalingMessageTypeCandidate,
	}

	gotSt2 := <-stationCh
	assert.Equal(t, stations.WebRTCSignalingMessageTypeCandidate, gotSt2.MessageType)

	// Closing ClientToStationCh exits the forwarding goroutine cleanly
	close(stream.ClientToStationCh)

	// Detach & sweep expired (sess-zero is unexpired so it is skipped)
	require.NoError(t, router.DetachClient(ctx, "sess-1"))
	time.Sleep(80 * time.Millisecond)
	require.NoError(t, router.SweepExpired(ctx))

	assert.Eventually(t, func() bool { return closedCount.Load() == 1 }, time.Second, 10*time.Millisecond)

	// CloseSession while attached accumulates played time and closes local conn
	require.NoError(t, router.CreateSession(ctx, "sess-2", "s1", 2, "g1", "l", 0))
	_, err = router.AttachClient(ctx, "sess-2")
	require.NoError(t, err)
	require.NoError(t, router.CloseSession(ctx, "sess-2"))
	require.NoError(t, router.CloseSession(ctx, "sess-2")) // idempotent

	// CloseStationSessions only closes s2's sessions, skipping sess-zero on s-other
	require.NoError(t, router.CreateSession(ctx, "sess-3", "s2", 3, "g1", "l", 0))
	require.NoError(t, router.CloseStationSessions(ctx, "s2"))

	assert.Eventually(t, func() bool { return closedCount.Load() == 3 }, time.Second, 10*time.Millisecond)
}

func TestNewStoresAndBuses_RedisDown(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	closed := closedClient(t)

	// LibraryLinksStore
	links := redis.NewLibraryLinksStore(closed)
	require.Error(t, links.Set(ctx, "s1", []library.StationGame{{GameID: "g1", SourceID: "1"}}, false))
	_, err := links.Drop(ctx, "s1")
	require.Error(t, err)
	_, err = links.Has(ctx, "g1")
	require.Error(t, err)
	_, err = links.HasAny(ctx, []string{"g1"})
	require.Error(t, err)
	_, _, err = links.SourceID(ctx, "s1", "g1")
	require.Error(t, err)
	_, err = links.Count(ctx, "s1")
	require.Error(t, err)

	// DistributedLock
	_, err = redis.NewDistributedLock(closed).Lock(ctx, "k")
	require.Error(t, err)

	// SavesGrantsStore
	grants := redis.NewSavesGrantsStore(closed)
	_, err = grants.Grant(ctx, "u1", "s1", time.Minute)
	require.Error(t, err)
	require.Error(t, grants.Undo(ctx, "u1", "s1", time.Now().Add(time.Minute)))
	require.Error(t, grants.Undo(ctx, "u1", "s1", time.Time{}))
	require.Error(t, grants.Revoke(ctx, "u1"))
	require.Error(t, grants.Forget(ctx, "u1"))
	_, err = grants.Forgotten(ctx, "u1")
	require.Error(t, err)
	_, err = grants.Granted(ctx, "u1", "s1")
	require.Error(t, err)

	// StationRegistry
	reg := redis.NewStationRegistry(closed, time.Minute)
	require.Error(t, reg.Register(ctx, stations.Station{ID: "s1"}, "hub-1"))
	_, err = reg.HasOwner(ctx, "s1")
	require.Error(t, err)
	_, _, err = reg.Owner(ctx, "s1")
	require.Error(t, err)
	_, _, err = reg.Address(ctx, "s1")
	require.Error(t, err)
	_, err = reg.DetachedAt(ctx, "10.0.0.2")
	require.Error(t, err)

	// CommandBus
	cbus := redis.NewCommandBus(slog.New(slog.DiscardHandler), closed)
	_, err = cbus.SendCommand(ctx, "s1", &stations.CommandMessage{ID: "c1", Timeout: time.Second})
	require.Error(t, err)

	// PlaySessionStore & PlaySessionRouter
	pstore := redis.NewPlaySessionStore(closed)
	sbus := redis.NewSignalingBus(slog.New(slog.DiscardHandler), closed)
	router := redis.NewPlaySessionRouter(pstore, sbus, time.Minute, nil)

	_, err = router.GetSession(ctx, "s1")
	require.Error(t, err)
	_, _, err = router.FindByOwner(ctx, 1)
	require.Error(t, err)
	_, err = router.ListSessions(ctx)
	require.Error(t, err)
	_, err = router.AttachClient(ctx, "s1")
	require.Error(t, err)
	_, err = pstore.AttachClient(ctx, "s1")
	require.Error(t, err)
	require.Error(t, router.DetachClient(ctx, "s1"))
	require.Error(t, router.CloseSession(ctx, "s1"))
	require.Error(t, router.CloseStationSessions(ctx, "s1"))
	require.Error(t, router.SweepExpired(ctx))
	require.Error(t, router.RouteToClient(ctx, &stations.WebRTCSignalingMessage{SessionID: "s1"}))
	require.Error(t, router.RouteToStation(ctx, &stations.WebRTCSignalingMessage{SessionID: "s1"}))
}
