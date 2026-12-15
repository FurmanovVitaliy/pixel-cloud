package stations_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCatalog knows games by the stations' names and counts the lookups.
type fakeCatalog struct {
	games   map[string]library.Game
	err     error
	lookups int
	asked   [][]string
}

func (c *fakeCatalog) Describe(_ context.Context, names ...string) (library.Game, bool, error) {
	c.lookups++

	c.asked = append(c.asked, names)
	if c.err != nil {
		return library.Game{}, false, c.err
	}

	game, ok := c.games[names[0]]

	return game, ok, nil
}

// Two stations whose folders name one game differently bring one catalog game; its name and
// description come from the catalog, which is asked once per station's name.
func TestStationGames_JoinedByCatalogName(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	catalog := &fakeCatalog{games: map[string]library.Game{
		"ELDEN RING":            {Name: "Elden Ring", Poster: "poster.jpg", Summary: "Rise, Tarnished."},
		"Elden Ring GOTY (GOG)": {Name: "Elden Ring", Poster: "poster.jpg"},
	}}
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client)).WithCatalog(catalog)
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &lcIDs{})

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", gamesMessage("src-1", "ELDEN RING")))
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-2", gamesMessage("src-2", "Elden Ring GOTY (GOG)")))
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", gamesMessage("src-3", "ELDEN RING")))

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	require.Len(t, games, 1)
	assert.Equal(t, "Elden Ring", games[0].Name)
	assert.Equal(t, "poster.jpg", games[0].Poster)
	assert.Equal(t, "Rise, Tarnished.", games[0].Summary)
	assert.Equal(t, 2, catalog.lookups, "a known station's name is not looked up again")
}

// Redis keeps how a station named a game only as a hash, and aliases kept under the plain name
// before are not read.
func TestStationGames_AliasKeepsNoStationName(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	storage := hubredis.NewLibraryStorage(client)
	catalog := &fakeCatalog{games: map[string]library.Game{"Witcher 3 (my copy)": {Name: "The Witcher 3"}}}
	lib := library.NewService(log, storage).WithCatalog(catalog)
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, lib, &lcIDs{})
	require.NoError(t, client.Set(ctx, "games:alias:Old Folder", "Old Game", 0))

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", gamesMessage("src-1", "Witcher 3 (my copy)")))

	keys, err := client.Keys(ctx, "games:alias*")
	require.NoError(t, err)

	for _, key := range keys {
		assert.NotContains(t, key, "my copy")
	}

	name, found, err := storage.CatalogName(ctx, "Witcher 3 (my copy)")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "The Witcher 3", name)
}

// Without an answer from the catalog the game keeps the station's name and stays playable.
func TestStationGames_StationNameWithoutCatalog(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	catalog := &fakeCatalog{err: errors.New("igdb is down")}
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client)).WithCatalog(catalog)
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &lcIDs{})

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", gamesMessage("src-1", "Some Indie Game")))

	catalog.err = nil

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-2", gamesMessage("src-2", "Unknown Homebrew")))

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)

	names := []string{}
	for _, game := range games {
		names = append(names, game.Name)
		assert.Empty(t, game.Poster)
	}

	assert.ElementsMatch(t, []string{"Some Indie Game", "Unknown Homebrew"}, names)
}

// One report spends a bounded number of catalog lookups and takes no name too long; the games
// it could not look up join with the next report.
func TestStationGames_ReportIsBounded(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	catalog := &fakeCatalog{games: map[string]library.Game{}}
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client)).WithCatalog(catalog)
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &lcIDs{})
	report := func() stations.StationMessage {
		games := []library.ReportedGame{{ID: "long", Name: strings.Repeat("x", 300)}}
		for i := range 60 {
			games = append(games, library.ReportedGame{ID: fmt.Sprint("src-", i), Name: fmt.Sprint("Game ", i)})
		}

		return libraryMessage(games...)
	}

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", report()))
	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	assert.Len(t, games, 50, "50 lookups, the other 10 wait")
	assert.Equal(t, 50, catalog.lookups)

	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", report()))
	games, err = libraryService.GamesLibrary(ctx)
	require.NoError(t, err)
	assert.Len(t, games, 60, "the next report brings the rest")

	for _, g := range games {
		assert.NotContains(t, g.Name, "xxxxx", "the too long name is left out")
	}
}

// The catalog is asked by the game's name and its folder's; a folder that says nothing new,
// or is too long, is not passed on.
func TestStationGames_CatalogAskedByNameAndFolder(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	log := slog.New(slog.DiscardHandler)
	catalog := &fakeCatalog{games: map[string]library.Game{"eldenring": {Name: "Elden Ring"}}}
	libraryService := library.NewService(log, hubredis.NewLibraryStorage(client)).WithCatalog(catalog)
	lc := stations.NewLifecycle(log, "hub-1", stations.NewMetadataService(log, hubredis.NewStationStorage(client)), nil, nil, libraryService, &lcIDs{})

	report := gamesMessage("src-1", "eldenring")
	report.GamesData.Games[0].Folder = "elden"
	report.GamesData.Games = append(report.GamesData.Games,
		library.ReportedGame{ID: "src-2", Name: "hades", Folder: "hades"},
		library.ReportedGame{ID: "src-3", Name: "celeste", Folder: strings.Repeat("a", 201)},
	)
	require.NoError(t, lc.ProcessStationMessage(ctx, "station-1", report))

	assert.Equal(t, [][]string{{"eldenring", "elden"}, {"hades"}, {"celeste"}}, catalog.asked)

	games, err := libraryService.GamesLibrary(ctx)
	require.NoError(t, err)

	names := make([]string, len(games))
	for i, game := range games {
		names[i] = game.Name
	}

	assert.ElementsMatch(t, []string{"Elden Ring", "hades", "celeste"}, names)
}
