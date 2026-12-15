package play_test

import (
	"context"
	"log/slog"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testRedisDB = 13

var redisTurn sync.Mutex

func newRedis(t *testing.T) redisClient.RedisClient {
	t.Helper()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	redisTurn.Lock()
	t.Cleanup(redisTurn.Unlock)

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	ctx := context.Background()
	client, err := redisClient.New(ctx, &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: testRedisDB,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	keys, err := client.Keys(ctx, "*")
	require.NoError(t, err)

	if len(keys) > 0 {
		require.NoError(t, client.Del(ctx, keys...))
	}

	t.Cleanup(func() { _ = client.Close() })

	return client
}

type seqIDs struct{ n atomic.Int64 }

func (s *seqIDs) GenerateID() string   { return "id-" + string(rune('a'+s.n.Add(1))) }
func (s *seqIDs) GenerateName() string { return s.GenerateID() }

type fakeStation struct {
	mu       sync.Mutex
	received []stations.CommandType
	// answered counts the answers sent; refused keeps those the hub no longer waited for.
	answered int
	refused  []error
}

func (f *fakeStation) answers() (int, []error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.answered, append([]error(nil), f.refused...)
}

func (f *fakeStation) types() []stations.CommandType {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]stations.CommandType(nil), f.received...)
}

const aliceID int64 = 1

type fakePlayers struct{}

func (fakePlayers) LoginAlive(_ context.Context, _ int64, login string) (bool, error) {
	return login != "revoked", nil
}

func (fakePlayers) VerifyPlayer(_ context.Context, creds play.Credentials) (play.Player, error) {
	switch creds.AccessToken {
	case "alice-token":
		return play.Player{UserID: aliceID, Username: "alice"}, nil
	case "bob-token":
		return play.Player{UserID: 2, Username: "bob"}, nil
	}

	return play.Player{}, play.ErrUnauthenticated
}

var alice = play.Credentials{AccessToken: "alice-token", SessionID: "a"}

func gamesMessage(sourceID, name string) stations.StationMessage {
	return stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Games: []library.ReportedGame{{ID: sourceID, Name: name}}, Hash: "h"},
	}
}

func loadMessage(load stations.Load) stations.StationMessage {
	return stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeLoad,
		LoadData:    &load,
	}
}

type testLocker struct {
	locks sync.Map
}

func (l *testLocker) Lock(_ context.Context, key string) (func(), error) {
	v, _ := l.locks.LoadOrStore(key, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()

	return mu.Unlock, nil
}

func newPlayWithStation(t *testing.T, answer func(stations.CommandType) *stations.CommandStatus) (*play.Service, *stations.Lifecycle, *stations.SignalingService, *fakeStation, *testLocker) {
	t.Helper()

	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	ids := &seqIDs{}
	commands := stations.NewCommandService(log, ids, 3*time.Second, 3)
	require.NoError(t, commands.RegisterStation(ctx, stations.Station{ID: "station-1", Address: "192.0.2.2"}))

	ch := make(chan *stations.CommandMessage, 10)
	require.NoError(t, commands.SetStationCommandChannel(ctx, "station-1", ch))

	fake := &fakeStation{}

	go func() {
		for cmd := range ch {
			fake.mu.Lock()
			fake.received = append(fake.received, cmd.CommandType)
			fake.mu.Unlock()

			if status := answer(cmd.CommandType); status != nil {
				err := commands.HandleCommandResponse(ctx, "station-1", &stations.CommandResponse{ID: cmd.ID, Status: *status})

				fake.mu.Lock()

				fake.answered++
				if err != nil {
					fake.refused = append(fake.refused, err)
				}
				fake.mu.Unlock()
			}
		}
	}()

	t.Cleanup(func() { close(ch) })

	signaling := stations.NewSignalingService(log, time.Hour)
	require.NoError(t, signaling.RegisterStation(ctx, "station-1"))
	t.Cleanup(func() { signaling.UnregisterStation(context.Background(), "station-1") })

	_, err := signaling.CreateSession(ctx, "session-1", "station-1", aliceID, "game-1")
	require.NoError(t, err)

	lc := stations.NewLifecycle(log, "hub-1", nil, commands, signaling, nil, ids)
	locker := &testLocker{}
	svc := play.NewService(log, nil, nil, commands, lc, play.NewLocalSessionRouter(signaling), ids, fakePlayers{}, nil).
		WithLocker(locker)
	lc.OnSessionEnded(svc.EndSessionFromStation)

	return svc, lc, signaling, fake, locker
}

func newPlayWithSession(t *testing.T) (*play.Service, *stations.Lifecycle, *stations.SignalingService, *fakeStation, *testLocker) {
	t.Helper()

	completed := stations.CommandStatusCompleted

	return newPlayWithStation(t, func(stations.CommandType) *stations.CommandStatus { return &completed })
}

func TestConnectPlayer_StartsStreamOnStation(t *testing.T) {
	t.Parallel()
	p, _, _, fake, _ := newPlayWithSession(t)

	_, err := p.ConnectPlayer(context.Background(), "session-1", alice)
	require.NoError(t, err)

	assert.Equal(t, []stations.CommandType{stations.CommandTypeStartPlaySession}, fake.types())
}

func TestConnectPlayer_GivesUpWhenPlayerLeftWhileWaiting(t *testing.T) {
	t.Parallel()
	p, _, signaling, fake, locker := newPlayWithSession(t)

	// The pause of the previous connection is still running.
	unlock, err := locker.Lock(context.Background(), "session:session-1")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)

	go func() {
		_, connectErr := p.ConnectPlayer(ctx, "session-1", alice)
		result <- connectErr
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()
	unlock()

	require.ErrorIs(t, <-result, context.Canceled)
	assert.Empty(t, fake.types(), "nobody is there to answer a new stream")

	_, err = signaling.AttachClient("session-1")
	require.NoError(t, err)
}

func TestConnectPlayer_DropsMessagesQueuedWhileWaiting(t *testing.T) {
	t.Parallel()
	p, _, signaling, _, locker := newPlayWithSession(t)
	stream, err := signaling.GetSession("session-1")
	require.NoError(t, err)

	unlock, err := locker.Lock(context.Background(), "session:session-1")
	require.NoError(t, err)

	result := make(chan error, 1)

	go func() {
		_, err := p.ConnectPlayer(context.Background(), "session-1", alice)
		result <- err
	}()

	time.Sleep(50 * time.Millisecond)

	require.NoError(t, signaling.RouteToClient(context.Background(), &stations.WebRTCSignalingMessage{SessionID: "session-1"}))
	unlock()

	require.NoError(t, <-result)
	assert.Empty(t, stream.StationToClientCh)
}

func TestPlayer_DirectoryName(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "user_42", play.Player{UserID: 42, Username: "some-github-login"}.DirectoryName())
}

func TestConnectPlayer_RejectsOtherUser(t *testing.T) {
	t.Parallel()
	p, _, signaling, fake, _ := newPlayWithSession(t)

	_, err := p.ConnectPlayer(context.Background(), "session-1", play.Credentials{AccessToken: "bob-token", SessionID: "b"})

	require.ErrorIs(t, err, play.ErrPlaySessionNotFound, "got %v", err)
	assert.Empty(t, fake.types(), "no stream may start for another user")

	_, err = signaling.AttachClient("session-1")
	require.NoError(t, err, "the owner must still be able to connect")
}

func TestConnectPlayer_RejectsUnverifiedPlayer(t *testing.T) {
	t.Parallel()
	p, _, _, fake, _ := newPlayWithSession(t)

	_, err := p.ConnectPlayer(context.Background(), "session-1", play.Credentials{AccessToken: "forged", SessionID: "x"})

	require.ErrorIs(t, err, play.ErrUnauthenticated, "got %v", err)
	assert.Empty(t, fake.types())
}

func TestConnectPlayer_WithoutCredentialsIsUnauthenticated(t *testing.T) {
	t.Parallel()
	p, _, _, _, _ := newPlayWithSession(t)

	_, err := p.ConnectPlayer(context.Background(), "session-1", play.Credentials{})

	assert.ErrorIs(t, err, play.ErrUnauthenticated, "got %v", err)
}

func TestCheckLogins_StopsTheGameOfARevokedLogin(t *testing.T) {
	t.Parallel()
	p, _, signaling, fake, _ := newPlayWithSession(t)
	stream, err := signaling.GetSession("session-1")
	require.NoError(t, err)

	stream.SetLoginSession("alice-login")
	p.CheckLogins(context.Background())
	assert.Empty(t, fake.types(), "a live login plays on")

	_, err = signaling.GetSession("session-1")
	require.NoError(t, err)

	stream.SetLoginSession("revoked")
	p.CheckLogins(context.Background())
	assert.Equal(t, []stations.CommandType{stations.CommandTypeStopPlaySession}, fake.types())

	_, err = signaling.GetSession("session-1")
	require.Error(t, err, "the session is closed")
	assert.True(t, p.SavesAllowed(context.Background(), "station-1", "user_1"), "the station may still send the final data")
}

func TestRouteToClient_PutsTheStationCertOnTheOffer(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	p, _, signaling, _, _ := newPlayWithSession(t)
	stream, err := signaling.GetSession("session-1")
	require.NoError(t, err)

	certs := map[string][]byte{"192.0.2.2": []byte("alice-pc cert"), "192.0.2.3": []byte("other cert")}

	p.WithStationCerts(func(_ context.Context, address string) ([]byte, error) { return certs[address], nil })

	foreign := &stations.WebRTCSignalingMessage{
		SessionID: "session-1", StationName: "station-2", MessageType: stations.WebRTCSignalingMessageTypeOffer,
		SessionDescription: &stations.SessionDescription{SDP: "v=0", Type: "offer"},
	}
	require.ErrorIs(t, p.RouteSignalingMessageToClient(ctx, foreign), play.ErrForeignSession)

	for _, msg := range []*stations.WebRTCSignalingMessage{
		{
			SessionID: "session-1", StationName: "station-1", MessageType: stations.WebRTCSignalingMessageTypeOffer,
			SessionDescription: &stations.SessionDescription{SDP: "v=0", Type: "offer"},
			StationCert:        []byte("forged by the station"),
		},
		{
			SessionID: "session-1", StationName: "station-1", MessageType: stations.WebRTCSignalingMessageTypeCandidate,
			IceCandidate: &stations.IceCandidate{Candidate: "candidate:1"},
		},
	} {
		require.NoError(t, p.RouteSignalingMessageToClient(ctx, msg))
	}

	offer := <-stream.StationToClientCh
	assert.Equal(t, []byte("alice-pc cert"), offer.StationCert)

	candidate := <-stream.StationToClientCh
	assert.Nil(t, candidate.StationCert, "only the offer carries it")
}

func TestConnectPlayer_KeepsTheSessionWhenTheStationDoesNotAnswer(t *testing.T) {
	t.Parallel()
	p, _, signaling, _, _ := newPlayWithStation(t, func(stations.CommandType) *stations.CommandStatus { return nil })

	_, err := p.ConnectPlayer(context.Background(), "session-1", alice)
	require.Error(t, err)

	_, err = signaling.GetSession("session-1")
	require.NoError(t, err, "the session stays")
	_, err = signaling.AttachClient("session-1")
	require.NoError(t, err, "the player may come back")
}

func TestConnectPlayer_StopsTheSessionTheStationDidNotStart(t *testing.T) {
	t.Parallel()

	failed, completed := stations.CommandStatusFailed, stations.CommandStatusCompleted
	p, _, signaling, fake, _ := newPlayWithStation(t, func(typ stations.CommandType) *stations.CommandStatus {
		if typ == stations.CommandTypeStartPlaySession {
			return &failed
		}

		return &completed
	})

	_, err := p.ConnectPlayer(context.Background(), "session-1", alice)
	require.Error(t, err)

	assert.Equal(t, []stations.CommandType{stations.CommandTypeStartPlaySession, stations.CommandTypeStopPlaySession}, fake.types())

	_, err = signaling.GetSession("session-1")
	require.Error(t, err, "the session is closed in the hub")
}

func TestCurrentPlay_ShowsThePlayersOwnSession(t *testing.T) {
	t.Parallel()
	p, _, signaling, _, _ := newPlayWithSession(t)

	stream, err := signaling.GetSession("session-1")
	require.NoError(t, err)
	stream.SetLoginSession("ipad-login")

	got, ok, err := p.CurrentPlay(context.Background(), alice)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, play.CurrentPlayDTO{GameID: "game-1", Connected: false, LoginSession: "ipad-login"}, got)

	_, err = signaling.AttachClient("session-1")
	require.NoError(t, err)
	got, _, err = p.CurrentPlay(context.Background(), alice)
	require.NoError(t, err)
	assert.True(t, got.Connected)

	_, ok, err = p.CurrentPlay(context.Background(), play.Credentials{AccessToken: "bob-token", SessionID: "b"})
	require.NoError(t, err)
	assert.False(t, ok)

	_, _, err = p.CurrentPlay(context.Background(), play.Credentials{})
	require.ErrorIs(t, err, play.ErrUnauthenticated)
}

func TestBindPlayer_TellsWhyItFailed(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	meta := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	sig := stations.NewSignalingService(log, time.Hour)
	ids := &seqIDs{}
	lc := stations.NewLifecycle(log, "hub-1", meta, nil, sig, libraryService, ids)
	p := play.NewService(log, libraryService, meta, nil, lc, play.NewLocalSessionRouter(sig), ids, fakePlayers{}, nil)

	_, err := p.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: "00000000-0000-4000-8000-000000000000"})
	require.ErrorIs(t, err, play.ErrGameNotFound)

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", gamesMessage("src-1", "Elden Ring")))
	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)

	_, err = p.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: games[0].ID})
	require.ErrorIs(t, err, play.ErrNoStationsAvailable)
	assert.NotErrorIs(t, err, play.ErrGameNotFound)
}

func TestBindPlayer_ReloadDuringCreateGetsTheSession(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	ids := &seqIDs{}
	commands := stations.NewCommandService(log, ids, time.Second, 0)
	signaling := stations.NewSignalingService(log, time.Hour)
	lc := stations.NewLifecycle(log, "hub-1", metadata, commands, signaling, libraryService, ids)
	p := play.NewService(log, libraryService, metadata, commands, lc, play.NewLocalSessionRouter(signaling), ids, fakePlayers{}, nil)

	stationID, err := lc.RegisterStation(ctx, stations.RegisterRequest{Country: "DE", City: "Berlin", Lat: 52.52, Lon: 13.40, PlayerSlots: 1})
	require.NoError(t, err)
	require.NoError(t, signaling.RegisterStation(ctx, stationID))
	t.Cleanup(func() { signaling.UnregisterStation(context.Background(), stationID) })
	require.NoError(t, lc.MarkStationConnected(ctx, stationID))
	require.NoError(t, lc.ProcessStationMessage(ctx, stationID, gamesMessage("src-1", "Elden Ring")))
	require.NoError(t, lc.ProcessStationMessage(ctx, stationID, loadMessage(stations.Load{PlayerSlots: 1})))

	ch := make(chan *stations.CommandMessage, 10)
	require.NoError(t, commands.SetStationCommandChannel(ctx, stationID, ch))
	t.Cleanup(func() { close(ch) })

	creates := make(chan struct{}, 10)

	go func() {
		for cmd := range ch {
			creates <- struct{}{}

			time.Sleep(200 * time.Millisecond)

			_ = commands.HandleCommandResponse(ctx, stationID, &stations.CommandResponse{ID: cmd.ID, Status: stations.CommandStatusCompleted})
		}
	}()

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	input := play.BindPlayerInputDTO{Credentials: alice, GameID: games[0].ID, Lat: 52.52, Lon: 13.40}

	reqCtx, reload := context.WithCancel(ctx)
	first := make(chan error, 1)

	go func() {
		_, bindErr := p.BindPlayer(reqCtx, input)
		first <- bindErr
	}()

	<-creates
	reload()

	id, err := p.BindPlayer(ctx, input)
	require.NoError(t, err)
	require.NoError(t, <-first)

	owned, ok := signaling.FindByOwner(aliceID)
	require.True(t, ok)
	assert.Equal(t, owned.SessionID, id)
	assert.Empty(t, creates, "one CreatePlaySession only")
}

func TestBindPlayer_TellsTheStationIsGettingSteamReady(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		code string
		want error
	}{
		"steam not ready": {"STEAM_NOT_READY", play.ErrStationSteamNotReady},
		"another failure": {"WORKFLOW_ERROR", play.ErrFailedToBindPlayerToStation},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			client := newRedis(t)
			log := slog.New(slog.DiscardHandler)
			libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
			metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
			ids := &seqIDs{}
			commands := stations.NewCommandService(log, ids, time.Second, 0)
			signaling := stations.NewSignalingService(log, time.Hour)
			lc := stations.NewLifecycle(log, "hub-1", metadata, commands, signaling, libraryService, ids)
			p := play.NewService(log, libraryService, metadata, commands, lc, play.NewLocalSessionRouter(signaling), ids, fakePlayers{}, nil)

			stationID, err := lc.RegisterStation(ctx, stations.RegisterRequest{Country: "DE", City: "Berlin", Lat: 52.52, Lon: 13.40, PlayerSlots: 1})
			require.NoError(t, err)
			require.NoError(t, signaling.RegisterStation(ctx, stationID))
			t.Cleanup(func() { signaling.UnregisterStation(context.Background(), stationID) })
			require.NoError(t, lc.MarkStationConnected(ctx, stationID))
			require.NoError(t, lc.ProcessStationMessage(ctx, stationID, gamesMessage("src-1", "Elden Ring")))
			require.NoError(t, lc.ProcessStationMessage(ctx, stationID, loadMessage(stations.Load{PlayerSlots: 1})))

			ch := make(chan *stations.CommandMessage, 10)
			require.NoError(t, commands.SetStationCommandChannel(ctx, stationID, ch))
			t.Cleanup(func() { close(ch) })

			go func() {
				for cmd := range ch {
					_ = commands.HandleCommandResponse(ctx, stationID, &stations.CommandResponse{
						ID: cmd.ID, Status: stations.CommandStatusFailed, ErrorCode: tc.code, ErrorMessage: "refused",
					})
				}
			}()

			games, err := libraryService.GamesLibrary(ctx)
			require.NoError(t, err)
			require.Len(t, games, 1)

			_, err = p.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: alice, GameID: games[0].ID, Lat: 52.52, Lon: 13.40})
			require.ErrorIs(t, err, tc.want)
		})
	}
}
