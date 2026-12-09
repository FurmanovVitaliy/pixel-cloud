package stations_test

import (
	"context"
	"log/slog"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testRedisDB is the only Redis database the station lifecycle tests use; it is emptied before each test.
const testRedisDB = 15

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

func gamesMessage(sourceID, name string) stations.StationMessage {
	return stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Games: []library.ReportedGame{{ID: sourceID, Name: name}}, Hash: "h"},
	}
}

func libraryMessage(games ...library.ReportedGame) stations.StationMessage {
	return stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeGames,
		GamesData:   &stations.ReportedGames{Games: games, Hash: "h"},
	}
}

func libraryNames(t *testing.T, libraryService *library.Service) []string {
	t.Helper()

	games, err := libraryService.GamesLibrary(context.Background())
	require.NoError(t, err)

	names := make([]string, 0, len(games))
	for i := range games {
		game := &games[i]
		names = append(names, game.Name)
	}

	return names
}

// A station that brings a game the library already has is a candidate for that game too:
// a re-registered station gets a new id while the old one may still be listed.
func TestStationWithKnownGameIsCandidateForIt(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &lcIDs{})

	require.NoError(t, lc.ProcessStationMessage(ctx, "old-station", gamesMessage("src-1", "Elden Ring")))
	require.NoError(t, lc.ProcessStationMessage(ctx, "new-station", gamesMessage("src-2", "Elden Ring")))

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.ElementsMatch(t, []string{"old-station", "new-station"}, libraryService.GameStations(ctx, games[0].ID))
}

// A starting hub has no station connected; whatever a previous process recorded goes, and
// its games are not shown; their cards go when the hub starts.
func TestDropStaleStations(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	lc := stations.NewLifecycle(log, "hub-1", metadata, nil, nil, libraryService, &lcIDs{})

	require.NoError(t, metadata.AddSatation(ctx, stations.Station{ID: "old-station"}))
	require.NoError(t, lc.ProcessStationMessage(ctx, "old-station", gamesMessage("src-1", "Elden Ring")))

	require.NoError(t, lc.DropStaleStations(ctx))

	keys, err := client.Keys(ctx, "stations:*")
	require.NoError(t, err)
	assert.Empty(t, keys)
	assert.Empty(t, libraryNames(t, libraryService))
}

// A station is connected because its command stream is, not because it reported games:
// a station with an empty library is connected too.
func TestStationIsConnectedWithoutGames(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	commands := stations.NewCommandService(log, &lcIDs{}, time.Second, 0)
	lc := stations.NewLifecycle(log, "hub-1", metadata, commands, nil, library.NewService(log, hubredis.NewLibraryStorage(client)), &lcIDs{})
	require.NoError(t, metadata.AddSatation(ctx, stations.Station{ID: "empty-station"}))

	require.NoError(t, lc.MarkStationConnected(ctx, "empty-station"))

	connected, err := client.SMembers(ctx, "stations:connected")
	require.NoError(t, err)
	assert.Equal(t, []string{"empty-station"}, connected)

	require.NoError(t, lc.DisconnectStation(ctx, "empty-station"))
	connected, err = client.SMembers(ctx, "stations:connected")
	require.NoError(t, err)
	assert.Empty(t, connected)
}

// A station back after a break keeps its name without registering again; the metadata its
// disconnect removed comes back with its stream, its place too, so it is a candidate again.
func TestStationBackAfterBreakIsCandidateAgain(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	commands := stations.NewCommandService(log, &lcIDs{}, time.Second, 0)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	lc := stations.NewLifecycle(log, "hub-1", metadata, commands, nil, libraryService, &lcIDs{})
	berlin := stations.RegisterRequest{Country: "DE", City: "Berlin", Lat: 52.52, Lon: 13.40, PlayerSlots: 1}
	stationID, err := lc.RegisterStation(ctx, berlin)
	require.NoError(t, err)
	require.NoError(t, lc.MarkStationConnected(ctx, stationID))

	require.NoError(t, lc.DisconnectStation(ctx, stationID))
	_, err = metadata.Station(ctx, stationID)
	require.Error(t, err, "the disconnect removes the station's metadata")

	require.NoError(t, lc.MarkStationConnected(ctx, stationID))
	require.NoError(t, lc.ProcessStationMessage(ctx, stationID, gamesMessage("src-1", "Elden Ring")))
	require.NoError(t, lc.ProcessStationMessage(ctx, stationID, stations.StationMessage{
		MessageType: stations.StationMessageTypeTask,
		TaskType:    stations.TaskTypeLoad,
		LoadData:    &stations.Load{PlayerSlots: 1},
	}))

	back, err := metadata.Station(ctx, stationID)
	require.NoError(t, err)
	assert.Equal(t, "Berlin", back.Geo.City)

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	found, err := metadata.FindOptimalStations(ctx, 13.40, 52.52, libraryService.GameStations(ctx, games[0].ID))
	require.NoError(t, err)
	assert.Equal(t, []string{stationID}, found)
}

// A report is the station's whole library: after a scan the hub sends the station its new id
// of a game, and a game the station no longer has leaves the station and, with no other
// station, the library.
func TestStationReportReplacesItsGames(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	metadata := stations.NewMetadataService(log, hubredis.NewStationStorage(client))
	lc := stations.NewLifecycle(log, "hub-1", metadata, nil, nil, libraryService, &lcIDs{})

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", libraryMessage(
		library.ReportedGame{ID: "1", Name: "Elden Ring"}, library.ReportedGame{ID: "2", Name: "Hades"},
	)))
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-2", libraryMessage(library.ReportedGame{ID: "1", Name: "Hades"})))
	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)

	ids := map[string]string{}
	for _, game := range games {
		ids[game.Name] = game.ID
	}

	// The rescan gave Elden Ring a new id and Hades left the disk.
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", libraryMessage(library.ReportedGame{ID: "3", Name: "Elden Ring"})))

	sourceID, ok := libraryService.SourceID(ctx, "station-1", ids["Elden Ring"])
	require.True(t, ok)
	assert.Equal(t, "3", sourceID)

	assert.Equal(t, 1, libraryService.StationGameCount(ctx, "station-1"))
	assert.Equal(t, []string{"station-2"}, libraryService.GameStations(ctx, ids["Hades"]), "the other station keeps the game")

	// Every game left the disk; Elden Ring had no other stations.
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", libraryMessage()))
	assert.Equal(t, []string{"Hades"}, libraryNames(t, libraryService))
	assert.Zero(t, libraryService.StationGameCount(ctx, "station-1"))
}
