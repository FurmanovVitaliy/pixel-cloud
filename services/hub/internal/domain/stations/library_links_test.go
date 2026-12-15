package stations_test

import (
	"context"
	"log/slog"
	"testing"

	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cancellingStore describes any app, and cancels the report on its cancelAt-th answer.
type cancellingStore struct {
	cancel   context.CancelFunc
	cancelAt int
	calls    int
}

func (s *cancellingStore) DescribeApp(_ context.Context, _ uint32) (library.Game, bool, error) {
	s.calls++
	if s.calls == s.cancelAt {
		s.cancel()
	}

	return library.Game{}, false, nil
}

// A report that stops halfway links the station to none of its games: no game shows without
// the station, and the station is no candidate for a game it has no source id of.
func TestInterruptedReportLinksNothing(t *testing.T) {
	t.Parallel()

	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	ctx, cancel := context.WithCancel(context.Background())
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client)).
		SteamMode(true).
		WithSteamCatalog(&cancellingStore{cancel: cancel, cancelAt: 2})
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &lcIDs{})

	require.Error(t, lc.ProcessStationMessage(ctx, "station-1", libraryMessage(
		library.ReportedGame{ID: "1", Name: "Valheim", SteamAppID: 892970},
		library.ReportedGame{ID: "2", Name: "Project Zomboid", SteamAppID: 108600},
		library.ReportedGame{ID: "3", Name: "Lethal Company", SteamAppID: 1966720},
	)))

	assert.Empty(t, libraryNames(t, libraryService))
	assert.Empty(t, libraryService.GameStations(ctx, library.SteamGameID(892970)))
	_, linked := libraryService.SourceID(ctx, "station-1", library.SteamGameID(892970))
	assert.False(t, linked)

	require.NoError(t, lc.DisconnectStation(context.Background(), "station-1"))
	assert.Empty(t, libraryNames(t, libraryService))
}

// A game shows only while a station has it; its card stays, and the station back with it
// brings it back under the same id.
func TestGameKeepsItsIDWhenStationComesBack(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client))
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &lcIDs{})

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", gamesMessage("1", "Elden Ring")))
	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	id := games[0].ID
	assert.Equal(t, library.NamedGameID("Elden Ring"), id)

	require.NoError(t, lc.DisconnectStation(ctx, "station-1"))
	assert.Empty(t, libraryNames(t, libraryService))

	_, err = libraryService.Game(ctx, id)
	require.ErrorIs(t, err, library.ErrGameNotFound, "a game no station has is not in the library")

	// The station is back under a new name.
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-2", gamesMessage("1", "Elden Ring")))
	game, err := libraryService.Game(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "Elden Ring", game.Name)

	// A new hub process starts with no cards; the game comes back under the same id.
	require.NoError(t, lc.DisconnectStation(ctx, "station-2"))
	dropped, err := libraryService.DropAll(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, dropped)
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-3", gamesMessage("1", "Elden Ring")))
	assert.Equal(t, []string{"station-3"}, libraryService.GameStations(ctx, id))
}

// A Steam game's id comes from its app id, whatever the station calls it.
func TestSteamGameIDIsItsAppID(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client)).SteamMode(true)
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &lcIDs{})

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", libraryMessage(library.ReportedGame{ID: "7", Name: "valheim", SteamAppID: 892970})))

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.Equal(t, library.SteamGameID(892970), games[0].ID)
	sourceID, ok := libraryService.SourceID(ctx, "station-1", games[0].ID)
	assert.True(t, ok)
	assert.Equal(t, "7", sourceID)
	assert.Equal(t, 1, libraryService.StationGameCount(ctx, "station-1"))
}
