package stations_test

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubRegistry struct {
	mu           sync.Mutex
	owners       map[string]string
	addresses    map[string]string
	detached     map[string]map[string]uint64
	regErr       error
	renewErr     error
	unregistered []string
	detachedSet  []string
}

func newStubRegistry() *stubRegistry {
	return &stubRegistry{
		owners:    map[string]string{},
		addresses: map[string]string{},
		detached:  map[string]map[string]uint64{},
	}
}

func (r *stubRegistry) Register(_ context.Context, st stations.Station, instanceID string) error {
	if r.regErr != nil {
		return r.regErr
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.owners[st.ID] = instanceID
	r.addresses[st.ID] = st.Address

	return nil
}

func (r *stubRegistry) RenewLease(_ context.Context, stationID, instanceID string) error {
	if r.renewErr != nil {
		return r.renewErr
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.owners[stationID] = instanceID

	return nil
}

func (r *stubRegistry) HasOwner(_ context.Context, stationID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	_, ok := r.owners[stationID]

	return ok, nil
}

func (r *stubRegistry) Owner(_ context.Context, stationID string) (string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	o, ok := r.owners[stationID]

	return o, ok, nil
}

func (r *stubRegistry) Address(_ context.Context, stationID string) (string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	a, ok := r.addresses[stationID]

	return a, ok, nil
}

func (r *stubRegistry) SetDetached(_ context.Context, stationID string, detached bool, _ uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if detached {
		r.detachedSet = append(r.detachedSet, stationID)
	}

	return nil
}

func (r *stubRegistry) DetachedAt(_ context.Context, address string) (map[string]uint64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := map[string]uint64{}
	maps.Copy(out, r.detached[address])

	return out, nil
}

func (r *stubRegistry) Unregister(_ context.Context, stationID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.owners, stationID)
	delete(r.addresses, stationID)
	r.unregistered = append(r.unregistered, stationID)

	return nil
}

type stubLibUpdater struct {
	resolveRes library.Resolved
	resolveErr error
	setErr     error
	dropCount  int
	dropErr    error
	dropped    []string
}

func (l *stubLibUpdater) Resolve(_ context.Context, _ string, _ []library.ReportedGame) (library.Resolved, error) {
	return l.resolveRes, l.resolveErr
}

func (l *stubLibUpdater) SetStationGames(_ context.Context, _ string, _ []library.StationGame, _ bool) error {
	return l.setErr
}

func (l *stubLibUpdater) DropStation(_ context.Context, stationID string) (int, error) {
	l.dropped = append(l.dropped, stationID)
	return l.dropCount, l.dropErr
}

func newTestLifecycle(repo *stubMetadataRepo, lib stations.LibraryUpdater) (*stations.Lifecycle, *stations.CommandService, *stations.SignalingService) {
	log := slog.New(slog.DiscardHandler)
	meta := stations.NewMetadataService(log, repo)
	cmds := stations.NewCommandService(log, &lcIDs{}, time.Second, 1)
	sig := stations.NewSignalingService(log, time.Minute)
	lc := stations.NewLifecycle(log, "hub-1", meta, cmds, sig, lib, &lcIDs{})

	return lc, cmds, sig
}

func TestLifecycle_RegisterCheckCallerAddressAndChannels(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := newStubMetadataRepo()
	lib := &stubLibUpdater{dropCount: 2}
	lc, cmds, _ := newTestLifecycle(repo, lib)
	reg := newStubRegistry()
	lc.WithRegistry(reg)

	var forgotten []string

	lc.OnStationUnregistered(func(_ context.Context, id string) {
		forgotten = append(forgotten, id)
	})

	// Seed a remote detached station, a local detached station, and a local active station on the same address.
	reg.detached["10.0.0.1"] = map[string]uint64{"remote-old": 1, "local-old": 1, "local-active": 1}

	require.NoError(t, cmds.RegisterStation(ctx, stations.Station{ID: "local-old", Address: "10.0.0.1"}))
	require.NoError(t, cmds.RegisterStation(ctx, stations.Station{ID: "local-active", Address: "10.0.0.1"}))
	require.NoError(t, cmds.SetStationCommandChannel(ctx, "local-active", make(chan *stations.CommandMessage, 1)))

	id, err := lc.RegisterStation(ctx, stations.RegisterRequest{
		Address: "10.0.0.1",
		City:    "Amsterdam",
		Lon:     4.9,
		Lat:     52.37,
	})
	require.NoError(t, err)
	assert.Contains(t, forgotten, "local-old")
	assert.Contains(t, forgotten, "remote-old")
	assert.Equal(t, "10.0.0.1", lc.StationAddress(ctx, id))
	assert.Empty(t, lc.StationAddress(ctx, "missing"))

	// Remote station address fallback via registry.
	reg.addresses["remote-live"] = "10.0.0.9"

	assert.Equal(t, "10.0.0.9", lc.StationAddress(ctx, "remote-live"))

	// CheckStationCaller: local match/mismatch, remote match/mismatch/empty, missing.
	require.NoError(t, lc.CheckStationCaller(ctx, id, "10.0.0.1"))
	require.ErrorIs(t, lc.CheckStationCaller(ctx, id, "10.0.0.2"), stations.ErrForeignStation)
	require.NoError(t, lc.CheckStationCaller(ctx, "remote-live", "10.0.0.9"))
	require.ErrorIs(t, lc.CheckStationCaller(ctx, "remote-live", "10.0.0.2"), stations.ErrForeignStation)
	require.ErrorIs(t, lc.CheckStationCaller(ctx, "remote-live", ""), stations.ErrForeignStation)
	require.ErrorIs(t, lc.CheckStationCaller(ctx, "unknown", "10.0.0.1"), stations.ErrStationNotFound)

	// LocalStations returns local-active and the newly registered station.
	assert.Len(t, lc.LocalStations(), 2)

	// RegisterStationForSignaling: missing vs present.
	require.ErrorIs(t, lc.RegisterStationForSignaling(ctx, "unknown"), stations.ErrStationNotFound)
	require.NoError(t, lc.RegisterStationForSignaling(ctx, id))

	// SetStationCommandChannel + MarkStationConnected + ClearStationCommandChannel.
	require.ErrorIs(t, lc.SetStationCommandChannel(ctx, "missing", make(chan *stations.CommandMessage)), stations.ErrStationNotFound)
	ch := make(chan *stations.CommandMessage, 1)
	require.NoError(t, lc.SetStationCommandChannel(ctx, id, ch))
	require.NoError(t, lc.MarkStationConnected(ctx, id))

	assert.False(t, lc.ClearStationCommandChannel(id, make(chan *stations.CommandMessage)))
	assert.True(t, lc.ClearStationCommandChannel(id, ch))
	assert.Contains(t, reg.detachedSet, id)

	// Registration errors from metadata or registry must fail with ErrStationRegistrationFailed.
	repo.addErr = errors.New("meta fail")
	_, err = lc.RegisterStation(ctx, stations.RegisterRequest{Address: "10.0.0.5"})
	require.ErrorIs(t, err, stations.ErrStationRegistrationFailed)

	repo.addErr = nil

	reg.regErr = errors.New("reg fail")
	_, err = lc.RegisterStation(ctx, stations.RegisterRequest{Address: "10.0.0.5"})
	require.ErrorIs(t, err, stations.ErrStationRegistrationFailed)
}

func TestLifecycle_StaleLiveLostSweepAndLeaseRenewal(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := newStubMetadataRepo()
	lib := &stubLibUpdater{dropErr: errors.New("drop warn")}
	lc, cmds, _ := newTestLifecycle(repo, lib)

	// Without registry, HasLiveStations is false and WatchLeases returns immediately.
	assert.False(t, lc.HasLiveStations(ctx))
	lc.WatchLeases(ctx, time.Millisecond)

	reg := newStubRegistry()
	lc.WithRegistry(reg)

	// HasLiveStations with list error, no owners, and an owner.
	repo.listErr = errors.New("list fail")

	assert.False(t, lc.HasLiveStations(ctx))

	repo.listErr = nil

	repo.list = []string{"st-free"}

	assert.False(t, lc.HasLiveStations(ctx))

	repo.list = []string{"st-free", "st-other", "st-mine"}
	reg.owners["st-other"] = "hub-2"
	reg.owners["st-mine"] = "hub-1"

	assert.True(t, lc.HasLiveStations(ctx))

	// DropStaleStations: skips hub-2, drops st-free and st-mine (owned by hub-1).
	require.NoError(t, lc.DropStaleStations(ctx))
	assert.Contains(t, reg.unregistered, "st-free")
	assert.Contains(t, reg.unregistered, "st-mine")
	assert.NotContains(t, reg.unregistered, "st-other")

	// DropStaleStations propagates ListStations error and joins DisconnectStation errors.
	repo.listErr = errors.New("list fail")

	require.Error(t, lc.DropStaleStations(ctx))

	repo.listErr = nil
	repo.delErr = errors.New("del fail")
	repo.list = []string{"st-free"}

	require.Error(t, lc.DropStaleStations(ctx))

	repo.delErr = nil

	// SweepLostStations: two-pass sweep (marks missing on pass 1, removes on pass 2).
	require.NoError(t, cmds.RegisterStation(ctx, stations.Station{ID: "st-local"}))

	repo.list = []string{"st-local", "st-other", "st-orphan"}
	reg.owners = map[string]string{"st-other": "hub-2"}

	lc.SweepLostStations(ctx) // pass 1: st-orphan marked missing, not removed yet
	assert.NotContains(t, lib.dropped, "st-orphan")

	// If DisconnectStation fails on pass 2, station stays marked missing.
	repo.delErr = errors.New("del fail")

	lc.SweepLostStations(ctx)

	repo.delErr = nil

	lc.SweepLostStations(ctx) // pass 2 succeeds
	assert.Contains(t, lib.dropped, "st-orphan")

	// ListStations error during SweepLostStations is handled safely.
	repo.listErr = errors.New("list fail")

	lc.SweepLostStations(ctx)

	repo.listErr = nil

	// WatchLostStations and WatchLeases run until context canceled.
	reg.renewErr = errors.New("renew warn")

	watchCtx, cancel := context.WithTimeout(ctx, 25*time.Millisecond)
	defer cancel()

	go lc.WatchLostStations(watchCtx, 5*time.Millisecond)

	lc.WatchLeases(watchCtx, 5*time.Millisecond)
}

func TestLifecycle_ProcessStationMessage(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := newStubMetadataRepo()
	lib := &stubLibUpdater{
		resolveRes: library.Resolved{Games: []library.StationGame{{GameID: "g1"}}},
	}
	lc, cmds, _ := newTestLifecycle(repo, lib)

	var ended atomic.Int32

	lc.OnSessionEnded(func(_ context.Context, stationID, sessionID string) {
		assert.Equal(t, "st-1", stationID)
		assert.Equal(t, "sess-1", sessionID)
		ended.Add(1)
	})

	// Unknown message / task types and nil payloads.
	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{MessageType: "bogus"}), stations.ErrUnknownMessageType)
	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{MessageType: stations.StationMessageTypeCommandResponse}), stations.ErrInvalidMessageData)
	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{MessageType: stations.StationMessageTypeTask, TaskType: "bogus"}), stations.ErrUnknownTaskType)
	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{MessageType: stations.StationMessageTypeTask, TaskType: stations.TaskTypeGames}), stations.ErrInvalidMessageData)
	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{MessageType: stations.StationMessageTypeTask, TaskType: stations.TaskTypeLoad}), stations.ErrInvalidMessageData)

	// CommandResponse forwarding error.
	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType:     stations.StationMessageTypeCommandResponse,
		CommandResponse: &stations.CommandResponse{ID: "missing"},
	}), stations.ErrCommandNotFound)

	// CommandResponse success.
	require.NoError(t, cmds.RegisterStation(ctx, stations.Station{ID: "st-1"}))

	ch := make(chan *stations.CommandMessage, 1)
	require.NoError(t, cmds.SetStationCommandChannel(ctx, "st-1", ch))

	doneCh := make(chan error, 1)

	go func() {
		_, err := cmds.SendCommand(ctx, "st-1", &stations.CommandMessage{ID: "cmd-ok"})
		doneCh <- err
	}()

	<-ch
	require.NoError(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType:     stations.StationMessageTypeCommandResponse,
		CommandResponse: &stations.CommandResponse{ID: "cmd-ok", Status: stations.CommandStatusCompleted},
	}))
	require.NoError(t, <-doneCh)

	// SessionEnded callback.
	require.NoError(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType:    stations.StationMessageTypeTask,
		TaskType:       stations.TaskTypeSessionEnded,
		EndedSessionID: "sess-1",
	}))
	assert.Equal(t, int32(1), ended.Load())

	// Load out-of-range checks, UpdateStationLoad error, and success.
	for _, bad := range []stations.Load{
		{CPU: -1}, {CPU: 101}, {RAM: -1}, {RAM: 101}, {GPU: -1}, {GPU: 101}, {NET: -1},
	} {
		require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
			MessageType: stations.StationMessageTypeTask,
			TaskType:    stations.TaskTypeLoad,
			LoadData:    &bad,
		}), stations.ErrInvalidMessageData)
	}

	repo.setLoadErr = errors.New("load fail")

	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeLoad,
		LoadData:    &stations.Load{CPU: 10, PlayerSlots: 1},
	}), stations.ErrFailedToUpdateLoad)

	repo.setLoadErr = nil

	require.NoError(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeLoad,
		LoadData:    &stations.Load{CPU: 10, PlayerSlots: 1},
	}))

	// Games update: resolve error, UpdateLibraryHash error, SetStationGames error, success.
	lib.resolveErr = errors.New("resolve fail")

	require.Error(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Hash: "h1"},
	}))

	lib.resolveErr = nil

	repo.setHashErr = errors.New("hash fail")

	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Hash: "h1"},
	}), stations.ErrFailedToUpdateGames)

	repo.setHashErr = nil

	lib.setErr = errors.New("set games fail")

	require.ErrorIs(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Hash: "h1"},
	}), stations.ErrFailedToUpdateGames)

	lib.setErr = nil

	require.NoError(t, lc.ProcessStationMessage(ctx, "st-1", stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Hash: "h1"},
	}))
}
