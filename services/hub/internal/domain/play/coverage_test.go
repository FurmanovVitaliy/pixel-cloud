package play_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stats"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memGameStore struct {
	games map[string]library.Game
	err   error
}

func (m *memGameStore) Games(context.Context) ([]library.Game, error) {
	if m.err != nil {
		return nil, m.err
	}

	out := make([]library.Game, 0, len(m.games))
	for id := range m.games {
		out = append(out, m.games[id])
	}

	return out, nil
}

func (m *memGameStore) Game(_ context.Context, id string) (library.Game, error) {
	if m.err != nil {
		return library.Game{}, m.err
	}

	g, ok := m.games[id]
	if !ok {
		return library.Game{}, library.ErrGameNotFound
	}

	return g, nil
}

func (m *memGameStore) AddGame(_ context.Context, g library.Game) error {
	m.games[g.ID] = g
	return nil
}

func (m *memGameStore) ExistsGame(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func (m *memGameStore) ExistsSteamGame(context.Context, uint32) (string, bool, error) {
	return "", false, nil
}

func (m *memGameStore) CatalogName(context.Context, string) (string, bool, error) {
	return "", false, nil
}
func (m *memGameStore) RememberCatalogName(context.Context, string, string) error { return nil }
func (m *memGameStore) DropAll(context.Context) (int, error)                      { return 0, nil }

type memStationRepo struct {
	stations map[string]stations.Station
	ready    []string
	err      error
}

func (r *memStationRepo) AddMetadata(_ context.Context, st stations.Station) error {
	r.stations[st.ID] = st
	return r.err
}
func (r *memStationRepo) SetLocation(context.Context, stations.Station) error  { return r.err }
func (r *memStationRepo) SetLoad(context.Context, string, stations.Load) error { return r.err }
func (r *memStationRepo) SetLibraryHash(context.Context, string, string) error { return r.err }
func (r *memStationRepo) SetConnection(context.Context, string, bool) error    { return r.err }
func (r *memStationRepo) SetAvailable(context.Context, string, bool) error     { return r.err }
func (r *memStationRepo) DeleteMetadata(context.Context, string) error         { return r.err }
func (r *memStationRepo) ListStations(context.Context) ([]string, error)       { return r.ready, r.err }

func (r *memStationRepo) ReadyStations(context.Context, []string) ([]string, error) {
	return r.ready, r.err
}

func (r *memStationRepo) Positions(context.Context, []string) (map[string]stations.GeoLocation, error) {
	return nil, r.err
}

func (r *memStationRepo) GetStation(_ context.Context, id string) (stations.Station, error) {
	if r.err != nil {
		return stations.Station{}, r.err
	}

	return r.stations[id], nil
}

type fakeRouter struct {
	play.SessionRouter
	createErr error
	listErr   error
	detachErr error
	routeErr  error
	sessions  []play.SessionInfo
}

func (f *fakeRouter) CreateSession(ctx context.Context, sessionID, stationName string, ownerID int64, gameID, loginSession string, hostID int64) error {
	if f.createErr != nil {
		return f.createErr
	}

	return f.SessionRouter.CreateSession(ctx, sessionID, stationName, ownerID, gameID, loginSession, hostID)
}

func (f *fakeRouter) ListSessions(ctx context.Context) ([]play.SessionInfo, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}

	if f.sessions != nil {
		return f.sessions, nil
	}

	return f.SessionRouter.ListSessions(ctx)
}

func (f *fakeRouter) DetachClient(ctx context.Context, sessionID string) error {
	if f.detachErr != nil {
		return f.detachErr
	}

	return f.SessionRouter.DetachClient(ctx, sessionID)
}

func (f *fakeRouter) RouteToClient(ctx context.Context, msg *stations.WebRTCSignalingMessage) error {
	if f.routeErr != nil {
		return f.routeErr
	}

	return f.SessionRouter.RouteToClient(ctx, msg)
}

func (f *fakeRouter) RouteToStation(ctx context.Context, msg *stations.WebRTCSignalingMessage) error {
	if f.routeErr != nil {
		return f.routeErr
	}

	return f.SessionRouter.RouteToStation(ctx, msg)
}

type errLocker struct{ err error }

func (l errLocker) Lock(context.Context, string) (func(), error) { return nil, l.err }

type fakeLimit struct {
	wait time.Duration
	err  error
}

func (l fakeLimit) Allow(context.Context, string) (time.Duration, error) { return l.wait, l.err }

type fakeStats struct {
	recorded []stats.Session
	err      error
}

func (s *fakeStats) Record(_ context.Context, sess stats.Session) error {
	s.recorded = append(s.recorded, sess)
	return s.err
}

func (s *fakeStats) Get(context.Context, int64) (stats.Summary, error) {
	return stats.Summary{Sessions: 3}, s.err
}

type flakyPlayers struct {
	fakePlayers
	aliveErr error
}

func (p flakyPlayers) LoginAlive(ctx context.Context, uid int64, s string) (bool, error) {
	if p.aliveErr != nil {
		return false, p.aliveErr
	}

	return p.fakePlayers.LoginAlive(ctx, uid, s)
}

type refreshSteamLibs struct {
	calls int
	err   error
}

func (r *refreshSteamLibs) Owned(_ context.Context, _ int64, _ uint64, refresh bool) (steam.Library, error) {
	r.calls++
	if r.err != nil {
		return steam.Library{}, r.err
	}

	if refresh {
		return steam.Library{Visible: true, AppIDs: []uint32{620}}, nil
	}

	return steam.Library{Visible: true, AppIDs: nil}, nil
}

func TestService_StatsAuthLimitsAndLocalRouter(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	sig := stations.NewSignalingService(log, time.Hour)
	local := play.NewLocalSessionRouter(sig)

	// LocalSessionRouter error & helper paths
	require.Error(t, local.CreateSession(ctx, "s1", "unregistered", 1, "g1", "l1", 0))
	require.Error(t, local.SetLoginSession(ctx, "missing", "l1"))
	_, err := local.AttachClient(ctx, "missing")
	require.Error(t, err)
	require.NoError(t, local.CloseStationSessions(ctx, "unregistered"))
	require.NoError(t, local.SweepExpired(ctx))
	require.Error(t, local.RouteToStation(ctx, &stations.WebRTCSignalingMessage{SessionID: "missing"}))

	// Nil / unconfigured Service LoginAlive, Mode, VerifyPlayer, MyStats, RecordClosedSession
	var nilSvc *play.Service

	alive, err := nilSvc.LoginAlive(ctx, 1, "a")
	require.NoError(t, err)
	assert.False(t, alive)

	svc := play.NewService(log, nil, nil, nil, nil, local, &seqIDs{}, fakePlayers{}, nil)
	assert.Equal(t, play.ModeCircle, svc.Mode())

	player, err := svc.VerifyPlayer(ctx, alice)
	require.NoError(t, err)
	assert.Equal(t, aliceID, player.UserID)

	alive, err = svc.LoginAlive(ctx, aliceID, "live")
	require.NoError(t, err)
	assert.True(t, alive)

	// MyStats: unauthenticated, without stats store, and with stats store
	_, err = svc.MyStats(ctx, play.Credentials{})
	require.ErrorIs(t, err, play.ErrUnauthenticated)

	emptySum, err := svc.MyStats(ctx, alice)
	require.NoError(t, err)
	assert.NotEmpty(t, emptySum.Badges)

	st := &fakeStats{}
	svc.WithStats(st, nil)
	sum, err := svc.MyStats(ctx, alice)
	require.NoError(t, err)
	assert.Equal(t, int64(3), sum.Sessions)

	play.RecordClosedSession(log, nil, stations.ClosedSession{})
	play.RecordClosedSession(log, st, stations.ClosedSession{PlayerID: 1, GameID: "g1", Played: time.Minute})
	assert.Len(t, st.recorded, 1)
	st.err = errors.New("stats down")
	play.RecordClosedSession(log, st, stations.ClosedSession{PlayerID: 1})
}

func TestPlay_BindConnectDisconnectAndEdgeBranches(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	ids := &seqIDs{}

	gameStore := &memGameStore{games: map[string]library.Game{"g1": {ID: "g1", Name: "Doom", SteamAppID: 620}}}
	lib := library.NewService(log, gameStore)
	require.NoError(t, lib.SetStationGames(ctx, "s1", []library.StationGame{{GameID: "g1", SourceID: "src1"}}, false))
	// s2 is in ReadyStations first, but has no SourceID in library -> triggers "no longer has the game"
	repo := &memStationRepo{
		stations: map[string]stations.Station{
			"s0": {ID: "s0", Load: stations.Load{PlayerSlots: 2}},
			"s1": {ID: "s1", Load: stations.Load{PlayerSlots: 1}},
			"s2": {ID: "s2", Load: stations.Load{PlayerSlots: 1}},
		},
		ready: []string{"s0", "s1", "s2"},
	}
	meta := stations.NewMetadataService(log, repo)
	commands := stations.NewCommandService(log, ids, 50*time.Millisecond, 0)
	sig := stations.NewSignalingService(log, time.Hour)
	require.NoError(t, sig.RegisterStation(ctx, "s1"))
	require.NoError(t, sig.RegisterStation(ctx, "s2"))
	t.Cleanup(func() {
		sig.UnregisterStation(context.Background(), "s1")
		sig.UnregisterStation(context.Background(), "s2")
	})
	require.NoError(t, lib.SetStationGames(ctx, "s2", []library.StationGame{{GameID: "g1", SourceID: "src2"}}, false))

	// Register s1 and s2 in commands; s1 has NO command channel (SendCommand errors), s2 completes or fails.
	require.NoError(t, commands.RegisterStation(ctx, stations.Station{ID: "s1", Address: "10.0.0.1"}))
	require.NoError(t, commands.RegisterStation(ctx, stations.Station{ID: "s2", Address: "10.0.0.2"}))

	ch2 := make(chan *stations.CommandMessage, 10)
	require.NoError(t, commands.SetStationCommandChannel(ctx, "s2", ch2))
	t.Cleanup(func() { close(ch2) })

	var s2Status atomicStatus
	s2Status.set(stations.CommandStatusFailed)

	go func() {
		for cmd := range ch2 {
			_ = commands.HandleCommandResponse(ctx, "s2", &stations.CommandResponse{
				ID: cmd.ID, Status: s2Status.get(), ErrorMessage: "boom",
			})
		}
	}()

	router := &fakeRouter{SessionRouter: play.NewLocalSessionRouter(sig)}
	lc := stations.NewLifecycle(log, "hub-1", meta, commands, sig, lib, ids)
	svc := play.NewService(log, lib, meta, commands, lc, router, ids, fakePlayers{}, nil)

	// Unauthenticated bind
	_, err := svc.BindPlayer(ctx, play.BindPlayerInputDTO{GameID: "g1"})
	require.ErrorIs(t, err, play.ErrUnauthenticated)

	// Rate limit error, refusal, and allow
	svc.WithPlayLimit(fakeLimit{err: errors.New("limit err")})
	_, err = svc.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "g1"})
	require.Error(t, err)

	svc.WithPlayLimit(fakeLimit{wait: 3 * time.Second})
	_, err = svc.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "g1"})
	require.ErrorIs(t, err, play.ErrTooManyPlays)

	svc.WithPlayLimit(fakeLimit{wait: 0})

	// Locker errors in BindPlayer, EndPlay, AdminForgetSaves, AdminRestoreSaves, ConnectPlayer, DisconnectPlayer
	svc.WithLocker(errLocker{err: errors.New("lock down")})
	_, err = svc.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "g1"})
	require.Error(t, err)
	require.Error(t, svc.EndPlay(ctx, alice, "g1"))
	require.Error(t, svc.AdminForgetSaves(ctx, aliceID))
	require.Error(t, svc.AdminRestoreSaves(ctx, aliceID, func() error { return nil }))
	svc.DisconnectPlayer(ctx, "any")

	// Restore working locker
	svc.WithLocker(&testLocker{})

	// Non-NotFound game lookup error
	gameStore.err = errors.New("db down")
	_, err = svc.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "g1"})
	require.ErrorIs(t, err, play.ErrFailedToGetGame)
	gameStore.err = nil

	// s0 has no SourceID, s1 fails SendCommand, s2 returns CommandStatusFailed -> ErrFailedToBindPlayerToStation
	_, err = svc.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "g1"})
	require.ErrorIs(t, err, play.ErrFailedToBindPlayerToStation)

	// s2 completes, but CreateSession fails -> falls through to bindFailure
	s2Status.set(stations.CommandStatusCompleted)

	router.createErr = errors.New("router down")

	svc.WithStats(&fakeStats{}, func(context.Context, string) (int64, error) { return 0, errors.New("no owner") })
	_, err = svc.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "g1"})
	require.ErrorIs(t, err, play.ErrFailedToBindPlayerToStation)

	// CreateSession succeeds and lookupStationOwner returns owner ID
	router.createErr = nil

	svc.WithStats(&fakeStats{}, func(context.Context, string) (int64, error) { return 77, nil })
	sessID, err := svc.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "g1"})
	require.NoError(t, err)

	// ConnectPlayer unknown session, lock error, and already-attached error
	_, err = svc.ConnectPlayer(ctx, "unknown-sess", alice)
	require.Error(t, err)

	svc.WithLocker(errLocker{err: errors.New("lock err")})
	_, err = svc.ConnectPlayer(ctx, sessID, alice)
	require.Error(t, err)
	svc.WithLocker(&testLocker{})

	_, err = svc.ConnectPlayer(ctx, sessID, alice)
	require.NoError(t, err)
	_, err = svc.ConnectPlayer(ctx, sessID, alice)
	require.ErrorIs(t, err, play.ErrPlayerAlreadyConnected)

	// DisconnectPlayer: DetachClient error, pause success, pause failure, and unknown session
	router.detachErr = errors.New("detach err")

	svc.DisconnectPlayer(ctx, sessID)

	router.detachErr = nil

	svc.DisconnectPlayer(ctx, sessID) // pauses cleanly on s2
	_, err = svc.ConnectPlayer(ctx, sessID, alice)
	require.NoError(t, err)

	s2Status.set(stations.CommandStatusFailed)
	svc.DisconnectPlayer(ctx, sessID) // logs warn when pause fails
	svc.DisconnectPlayer(ctx, "gone-sess")

	// RouteSignalingMessageToClient & attachStationCert & RouteSignalingMessageToStation
	require.Error(t, svc.RouteSignalingMessageToClient(ctx, &stations.WebRTCSignalingMessage{SessionID: "gone"}))

	// Offer without stationCerts configured
	require.NoError(t, svc.RouteSignalingMessageToClient(ctx, &stations.WebRTCSignalingMessage{
		SessionID: sessID, StationName: "s2", MessageType: stations.WebRTCSignalingMessageTypeOffer,
	}))
	// Offer when stationCerts errors, and when it returns nil cert
	svc.WithStationCerts(func(context.Context, string) ([]byte, error) { return nil, errors.New("cert err") })
	require.NoError(t, svc.RouteSignalingMessageToClient(ctx, &stations.WebRTCSignalingMessage{
		SessionID: sessID, StationName: "s2", MessageType: stations.WebRTCSignalingMessageTypeOffer,
	}))
	svc.WithStationCerts(func(context.Context, string) ([]byte, error) { return nil, nil })
	require.NoError(t, svc.RouteSignalingMessageToClient(ctx, &stations.WebRTCSignalingMessage{
		SessionID: sessID, StationName: "s2", MessageType: stations.WebRTCSignalingMessageTypeOffer,
	}))

	router.routeErr = errors.New("bus down")

	require.Error(t, svc.RouteSignalingMessageToClient(ctx, &stations.WebRTCSignalingMessage{
		SessionID: sessID, StationName: "s2", MessageType: stations.WebRTCSignalingMessageTypeCandidate,
	}))
	require.Error(t, svc.RouteSignalingMessageToStation(ctx, &stations.WebRTCSignalingMessage{SessionID: sessID}))

	router.routeErr = nil

	require.NoError(t, svc.RouteSignalingMessageToStation(ctx, &stations.WebRTCSignalingMessage{SessionID: sessID}))

	// AdminStations sorting (2 stations: s1, s2) and AdminPlaySessions sorting & list error
	adminStations, err := svc.AdminStations(ctx)
	require.NoError(t, err)
	assert.Len(t, adminStations, 2)

	// Create second session so AdminPlaySessions sorts 2 sessions
	require.NoError(t, router.CreateSession(ctx, "older-sess", "s2", 2, "g1", "", 0))
	assert.Len(t, svc.AdminPlaySessions(ctx), 2)

	router.listErr = errors.New("list err")

	assert.Nil(t, svc.AdminPlaySessions(ctx))
	svc.CheckLogins(ctx) // logs warn on list error

	router.listErr = nil

	// stopPlaySession when station answers CommandStatusFailed (s2Status is Failed right now)
	require.NoError(t, svc.AdminStopPlaySession(ctx, sessID))
	svc.EndSessionFromStation(ctx, "s2", "already-closed")
}

type stubBus struct {
	resp *stations.CommandResponse
	err  error
}

func (b *stubBus) SendCommand(context.Context, string, *stations.CommandMessage) (*stations.CommandResponse, error) {
	return b.resp, b.err
}

func (b *stubBus) SubscribeStation(context.Context, string, func(context.Context, *stations.CommandMessage) (*stations.CommandResponse, error)) func() {
	return func() {}
}

func TestPlay_WatchLoginsSteamAndTimeoutDetachError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	ids := &seqIDs{}

	// 1. ConnectPlayer timeout when DetachClient also fails, plus non-completed command responses via CommandBus
	bus := &stubBus{err: stations.ErrCommandTimeout}
	commands := stations.NewCommandService(log, ids, 30*time.Millisecond, 0).WithCommandBus(bus)

	sig := stations.NewSignalingService(log, time.Hour)
	require.NoError(t, sig.RegisterStation(ctx, "s-remote"))
	t.Cleanup(func() { sig.UnregisterStation(context.Background(), "s-remote") })

	_, err := sig.CreateSession(ctx, "s-timeout", "s-remote", aliceID, "g1")
	require.NoError(t, err)

	router := &fakeRouter{
		SessionRouter: play.NewLocalSessionRouter(sig),
		detachErr:     errors.New("detach failed"),
	}
	lc := stations.NewLifecycle(log, "hub-1", nil, commands, sig, nil, ids)
	flaky := &flakyPlayers{aliveErr: errors.New("auth flaky")}
	svc := play.NewService(log, nil, nil, commands, lc, router, ids, flaky, nil)

	_, err = svc.ConnectPlayer(ctx, "s-timeout", alice)
	require.ErrorIs(t, err, stations.ErrCommandTimeout)

	router.detachErr = nil
	_ = sig.DetachClient("s-timeout")

	// Non-completed response with nil error from bus in ConnectPlayer, DisconnectPlayer, stopPlaySession, and BindPlayer
	bus.err = nil
	bus.resp = &stations.CommandResponse{Status: stations.CommandStatusFailed, ErrorMessage: "failed"}
	_, err = svc.ConnectPlayer(ctx, "s-timeout", alice)
	require.ErrorIs(t, err, play.ErrFailedToStartPlaySession)

	_, err = sig.CreateSession(ctx, "s-pause", "s-remote", aliceID, "g1")
	require.NoError(t, err)
	_, err = sig.AttachClient("s-pause")
	require.NoError(t, err)
	svc.DisconnectPlayer(ctx, "s-pause")
	require.NoError(t, svc.AdminStopPlaySession(ctx, "s-pause"))

	// 2. WatchLogins ticks and CheckLogins skips empty LoginSession and logs LoginAlive error
	router.sessions = []play.SessionInfo{
		{SessionID: "no-login", LoginSession: ""},
		{SessionID: "with-login", OwnerID: aliceID, LoginSession: "tok"},
	}
	watchCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		svc.WatchLogins(watchCtx, 15*time.Millisecond)
		close(done)
	}()

	time.Sleep(35 * time.Millisecond)
	cancel()
	<-done

	// 3. Steam branches + BindPlayer non-completed response with nil error
	gameStore := &memGameStore{games: map[string]library.Game{"g1": {ID: "g1", Name: "Portal 2", SteamAppID: 620}}}
	lib := library.NewService(log, gameStore)
	require.NoError(t, lib.SetStationGames(ctx, "s-remote", []library.StationGame{{GameID: "g1", SourceID: "src1"}}, false))

	repo := &memStationRepo{stations: map[string]stations.Station{}, ready: nil}
	meta := stations.NewMetadataService(log, repo)
	sig2 := stations.NewSignalingService(log, time.Hour)

	steamSvc := play.NewService(log, lib, meta, commands, lc, play.NewLocalSessionRouter(sig2), ids, steamPlayers{}, nil).
		WithMode(play.ModeSteam)

	// With nil steamLibraries, ownership check passes and fails at candidateStations
	_, err = steamSvc.BindPlayer(ctx, play.BindPlayerInputDTO{
		Credentials: play.Credentials{AccessToken: "alice-token", SessionID: "s"},
		GameID:      "g1",
	})
	require.ErrorIs(t, err, play.ErrNoStationsAvailable)

	// With refreshSteamLibs: first Owned(false) doesn't own 620, second Owned(true) owns 620, then station s-remote returns StatusFailed with nil err
	repo.stations["s-remote"] = stations.Station{ID: "s-remote", Load: stations.Load{PlayerSlots: 1}}
	repo.ready = []string{"s-remote"}
	refLibs := &refreshSteamLibs{}
	steamSvc.WithSteamLibraries(refLibs)
	_, err = steamSvc.BindPlayer(ctx, play.BindPlayerInputDTO{
		Credentials: play.Credentials{AccessToken: "alice-token", SessionID: "s"},
		GameID:      "g1",
	})
	require.ErrorIs(t, err, play.ErrFailedToBindPlayerToStation)
	assert.Equal(t, 2, refLibs.calls)

	// PlayerSteamLibrary when GamesLibrary errors, and when Steam API errors (Unavailable = true)
	gameStore.err = errors.New("games db err")
	_, err = steamSvc.PlayerSteamLibrary(ctx, play.Player{UserID: 1, SteamID: 111}, true)
	require.Error(t, err)
	gameStore.err = nil

	refLibs.err = errors.New("steam api down")
	dto, err := steamSvc.PlayerSteamLibrary(ctx, play.Player{UserID: 1, SteamID: 111}, false)
	require.NoError(t, err)
	assert.True(t, dto.Unavailable)
}

type atomicStatus struct {
	mu sync.Mutex
	st stations.CommandStatus
}

func (a *atomicStatus) set(s stations.CommandStatus) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.st = s
}

func (a *atomicStatus) get() stations.CommandStatus {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.st
}
