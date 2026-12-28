package play_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type adminFixture struct {
	p         *play.Service
	lc        *stations.Lifecycle
	commands  *stations.CommandService
	signaling *stations.SignalingService
	library   *library.Service
}

func newAdmin(t *testing.T) (adminFixture, *fakeStation) {
	t.Helper()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	ids := &seqIDs{}
	f := adminFixture{
		commands:  stations.NewCommandService(log, ids, 3*time.Second, 0),
		signaling: stations.NewSignalingService(log, time.Hour),
		library:   library.NewService(log, hubredis.NewLibraryStorage(client)),
	}
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	f.lc = stations.NewLifecycle(log, "hub-1", metadata, f.commands, f.signaling, f.library, ids)
	f.p = play.NewService(log, f.library, metadata, f.commands, f.lc, play.NewLocalSessionRouter(f.signaling), ids, fakePlayers{}, nil)

	require.NoError(t, f.commands.RegisterStation(ctx, stations.Station{ID: "station-1", Address: "192.0.2.2"}))
	require.NoError(t, metadata.AddSatation(ctx, stations.Station{ID: "station-1"}))
	require.NoError(t, f.signaling.RegisterStation(ctx, "station-1"))
	t.Cleanup(func() { f.signaling.UnregisterStation(context.Background(), "station-1") })

	ch := make(chan *stations.CommandMessage, 10)
	require.NoError(t, f.commands.SetStationCommandChannel(ctx, "station-1", ch))

	fake := &fakeStation{}

	go func() {
		for cmd := range ch {
			fake.mu.Lock()
			fake.received = append(fake.received, cmd.CommandType)
			fake.mu.Unlock()

			_ = f.commands.HandleCommandResponse(ctx, "station-1", &stations.CommandResponse{ID: cmd.ID, Status: stations.CommandStatusCompleted})
		}
	}()

	t.Cleanup(func() { close(ch) })

	return f, fake
}

func TestAdminStations(t *testing.T) {
	t.Parallel()
	f, _ := newAdmin(t)
	ctx := context.Background()
	require.NoError(t, f.lc.ProcessStationMessage(ctx, "station-1", loadMessage(stations.Load{CPU: 12, GPU: 30, PlayerSlots: 2})))
	require.NoError(t, f.lc.ProcessStationMessage(ctx, "station-1", gamesMessage("src-1", "Elden Ring")))

	listed, err := f.p.AdminStations(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	s := listed[0]
	assert.Equal(t, "station-1", s.Name)
	assert.Equal(t, "192.0.2.2", s.Address)
	assert.WithinDuration(t, time.Now(), s.ConnectedSince, time.Minute)
	assert.InDelta(t, float32(12), s.Load.CPU, 1e-6)
	assert.Equal(t, uint32(2), s.Load.PlayerSlots)
	assert.Equal(t, 1, s.Games)
	assert.True(t, s.Available)
	assert.True(t, s.Connected)
}

func TestAdminStations_Disconnected(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	ids := &seqIDs{}
	commands := stations.NewCommandService(log, ids, time.Second, 0)
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	sig := stations.NewSignalingService(log, time.Hour)
	lib := library.NewService(log, hubredis.NewLibraryStorage(client))
	lc := stations.NewLifecycle(log, "hub-1", metadata, commands, sig, lib, ids)
	p := play.NewService(log, lib, metadata, commands, lc, play.NewLocalSessionRouter(sig), ids, fakePlayers{}, nil)
	require.NoError(t, commands.RegisterStation(ctx, stations.Station{ID: "station-1", Address: "192.0.2.2"}))

	ch := make(chan *stations.CommandMessage, 1)
	require.NoError(t, commands.SetStationCommandChannel(ctx, "station-1", ch))
	lc.ClearStationCommandChannel("station-1", ch)

	listed, err := p.AdminStations(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.False(t, listed[0].Connected)
}

func TestAdminPlaySessions_AndStop(t *testing.T) {
	t.Parallel()
	f, fake := newAdmin(t)
	ctx := context.Background()
	require.NoError(t, f.lc.ProcessStationMessage(ctx, "station-1", gamesMessage("src-1", "Elden Ring")))
	games, err := f.library.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	_, err = f.signaling.CreateSession(ctx, "2b5a6f2e-0000-4000-8000-000000000001", "station-1", aliceID, games[0].ID)
	require.NoError(t, err)

	sessions := f.p.AdminPlaySessions(ctx)
	require.Len(t, sessions, 1)
	assert.Equal(t, play.AdminPlaySessionDTO{
		ID: "2b5a6f2e-0000-4000-8000-000000000001", PlayerID: aliceID, GameID: games[0].ID, GameName: "Elden Ring",
		Station: "station-1", Started: sessions[0].Started,
	}, sessions[0])
	assert.WithinDuration(t, time.Now(), sessions[0].Started, time.Minute)

	require.ErrorIs(t, f.p.AdminStopPlaySession(ctx, "2b5a6f2e-0000-4000-8000-000000000002"), play.ErrPlaySessionNotFound)
	assert.Empty(t, fake.types(), "an unknown session sends the station nothing")

	require.NoError(t, f.p.AdminStopPlaySession(ctx, "2b5a6f2e-0000-4000-8000-000000000001"))
	assert.Equal(t, []stations.CommandType{stations.CommandTypeStopPlaySession}, fake.types())
	assert.Empty(t, f.p.AdminPlaySessions(ctx))
}

func TestStationLoad_FastTrafficKeepsTheStationInPlay(t *testing.T) {
	t.Parallel()
	f, _ := newAdmin(t)
	ctx := context.Background()
	require.NoError(t, f.lc.ProcessStationMessage(ctx, "station-1", loadMessage(stations.Load{CPU: 12, NET: 110, PlayerSlots: 1})))

	listed, err := f.p.AdminStations(ctx)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.InDelta(t, float32(110), listed[0].Load.NET, 1e-6)
	assert.True(t, listed[0].Available)

	require.ErrorIs(t, f.lc.ProcessStationMessage(ctx, "station-1", loadMessage(stations.Load{CPU: 120, PlayerSlots: 1})), stations.ErrInvalidMessageData)
}

type steamStore map[uint32]library.Game

func (s steamStore) DescribeApp(_ context.Context, appID uint32) (library.Game, bool, error) {
	game, ok := s[appID]
	return game, ok, nil
}

func steamGamesMessage(games ...library.ReportedGame) stations.StationMessage {
	return stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Games: games, Hash: "h"},
	}
}

func TestSteamModeMatchesGamesByAppID(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client)).
		SteamMode(true).
		WithSteamCatalog(steamStore{367520: {Name: "Hollow Knight", Summary: "Forge your own path."}})
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &seqIDs{})

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-a", steamGamesMessage(
		library.ReportedGame{ID: "a-1", Name: "Hollow Knight", SteamAppID: 367520},
		library.ReportedGame{ID: "a-2", Name: "Some Folder Game"},
	)))
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-b", steamGamesMessage(
		library.ReportedGame{ID: "b-1", Name: "hollow_knight", SteamAppID: 367520},
	)))

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.Equal(t, "Hollow Knight", games[0].Name)
	assert.Equal(t, "Forge your own path.", games[0].Summary)
	assert.Equal(t, uint32(367520), games[0].SteamAppID)
	assert.ElementsMatch(t, []string{"station-a", "station-b"}, libraryService.GameStations(ctx, games[0].ID))
}

func TestSteamModeKeepsStationNameWithoutStore(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client)).
		SteamMode(true).
		WithSteamCatalog(steamStore{})
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &seqIDs{})

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-a", steamGamesMessage(
		library.ReportedGame{ID: "a-1", Name: "Delisted Game", SteamAppID: 42},
	)))

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.Equal(t, "Delisted Game", games[0].Name)
	assert.Equal(t, uint32(42), games[0].SteamAppID)
}

type steamPlayers struct{ fakePlayers }

func (steamPlayers) VerifyPlayer(_ context.Context, creds play.Credentials) (play.Player, error) {
	switch creds.AccessToken {
	case "alice-token":
		return play.Player{UserID: 1, SteamID: 111}, nil
	case "bob-token":
		return play.Player{UserID: 2}, nil
	case "carol-token":
		return play.Player{UserID: 3, SteamID: 333}, nil
	}

	return play.Player{}, play.ErrUnauthenticated
}

type steamAccounts struct {
	libs      map[uint64]steam.Library
	refreshes int
}

func (s *steamAccounts) Owned(_ context.Context, _ int64, steamID uint64, refresh bool) (steam.Library, error) {
	if refresh {
		s.refreshes++
	}

	lib, ok := s.libs[steamID]
	if !ok {
		return steam.Library{}, errors.New("steam is down")
	}

	return lib, nil
}

func (s *steamAccounts) Achievements(_ context.Context, steamID uint64, appID uint32) (*steam.Achievements, error) {
	if !s.libs[steamID].Owns(appID) {
		return nil, errors.New("unavailable")
	}

	return &steam.Achievements{Total: 7, Unlocked: 2}, nil
}

func TestSteamModeBindChecksOwnership(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	meta := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	sig := stations.NewSignalingService(log, time.Hour)
	ids := &seqIDs{}
	accounts := &steamAccounts{libs: map[uint64]steam.Library{
		111: {Visible: true, AppIDs: []uint32{620}},
		333: {Visible: false},
	}}
	lc := stations.NewLifecycle(log, "hub-1", meta, nil, sig, libraryService, ids)
	p := play.NewService(log, libraryService, meta, nil, lc, play.NewLocalSessionRouter(sig), ids, steamPlayers{}, nil).
		WithMode(play.ModeSteam).
		WithSteamLibraries(accounts)
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", steamGamesMessage(
		library.ReportedGame{ID: "s-1", Name: "Portal 2", SteamAppID: 620},
		library.ReportedGame{ID: "s-2", Name: "Half-Life", SteamAppID: 70},
	)))

	gameIDs := map[uint32]string{}
	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)

	for _, g := range games {
		gameIDs[g.SteamAppID] = g.ID
	}

	bind := func(token string, appID uint32) error {
		_, bindPlayerErr := p.BindPlayer(ctx, play.BindPlayerInputDTO{Credentials: play.Credentials{AccessToken: token, SessionID: "s"}, GameID: gameIDs[appID]})
		return bindPlayerErr
	}

	require.ErrorIs(t, bind("bob-token", 620), play.ErrSteamNotLinked)
	require.ErrorIs(t, bind("carol-token", 620), play.ErrSteamLibraryHidden)
	require.ErrorIs(t, bind("alice-token", 70), play.ErrGameNotOwned)
	assert.Equal(t, 1, accounts.refreshes, "a game not in the list is asked once more before the refusal")
	require.ErrorIs(t, bind("alice-token", 620), play.ErrNoStationsAvailable)

	delete(accounts.libs, 111)
	require.ErrorIs(t, bind("alice-token", 70), play.ErrNoStationsAvailable, "Steam down: the Steam client decides")

	p.WithSteamAchievements(accounts)
	accounts.libs[111] = steam.Library{Visible: true, AppIDs: []uint32{620, 999}}
	lib, err := p.PlayerSteamLibrary(ctx, play.Player{UserID: 1, SteamID: 111}, false)
	require.NoError(t, err)
	assert.True(t, lib.Linked)
	assert.True(t, lib.Visible)
	assert.Equal(t, []string{gameIDs[620]}, lib.OwnedGameIDs)
	assert.True(t, lib.AchievementsSupported)
	assert.Nil(t, lib.Playtime, "Steam told no activity")

	accounts.libs[111] = steam.Library{Visible: true, AppIDs: []uint32{620, 70}, Activity: map[uint32]steam.GameActivity{
		620: {PlayedMinutes: 90, LastPlayedAt: 1_700_000_000},
		70:  {},
	}}
	lib, err = p.PlayerSteamLibrary(ctx, play.Player{UserID: 1, SteamID: 111}, false)
	require.NoError(t, err)
	assert.Equal(t, map[string]play.SteamGamePlaytime{
		gameIDs[620]: {Played: 90 * time.Minute, LastPlayedAt: time.Unix(1_700_000_000, 0).UTC()},
	}, lib.Playtime, "a game Steam told no time of has no playtime")

	accounts.libs[111] = steam.Library{Visible: true, AppIDs: []uint32{70}, Activity: map[uint32]steam.GameActivity{70: {PlayedMinutes: 5}}}
	lib, err = p.PlayerSteamLibrary(ctx, play.Player{UserID: 1, SteamID: 111}, false)
	require.NoError(t, err)
	assert.Equal(t, map[string]play.SteamGamePlaytime{gameIDs[70]: {Played: 5 * time.Minute}}, lib.Playtime,
		"a game played but with no last time has only its time")

	accounts.libs[111] = steam.Library{Visible: true, AppIDs: []uint32{620}}
	owned := []string{gameIDs[620]}
	player := play.Player{UserID: 1, SteamID: 111}
	game := library.Game{ID: gameIDs[620], SteamAppID: 620}
	assert.Nil(t, p.PlayerAchievements(ctx, player, game, nil))
	assert.Equal(t, &steam.Achievements{Total: 7, Unlocked: 2}, p.PlayerAchievements(ctx, player, game, owned))
	delete(accounts.libs, 111)
	assert.Nil(t, p.PlayerAchievements(ctx, player, game, owned))

	lib, err = p.PlayerSteamLibrary(ctx, play.Player{UserID: 3, SteamID: 333}, false)
	require.NoError(t, err)
	assert.False(t, lib.Visible)
	assert.False(t, lib.AchievementsSupported)
	assert.Empty(t, lib.Playtime)

	lib, err = p.PlayerSteamLibrary(ctx, play.Player{UserID: 2}, false)
	require.NoError(t, err)
	assert.False(t, lib.Linked)
}
