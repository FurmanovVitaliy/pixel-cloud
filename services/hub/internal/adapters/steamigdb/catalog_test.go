package steamigdb

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// answer is what a fake catalog says about the app; calls counts the questions.
type answer struct {
	game  library.Game
	found bool
	err   error
	calls int
}

type fakeStore struct{ answer }

func (f *fakeStore) DescribeApp(context.Context, uint32) (library.Game, bool, error) {
	f.calls++
	return f.game, f.found, f.err
}

type fakeExtras struct{ answer }

func (f *fakeExtras) DescribeSteamApp(context.Context, uint32) (library.Game, bool, error) {
	f.calls++
	return f.game, f.found, f.err
}

func steamGame() library.Game {
	return library.Game{
		Name: "HK", URL: "https://store.steampowered.com/app/367520", Poster: "p", Summary: "s",
		Rating: 87, Screenshots: []string{"h", "s1"}, Genres: []string{"Action"},
		Developer: "Team Cherry", Publisher: "Team Cherry", ReleaseDate: 2017, SteamAppID: 367520,
	}
}

func igdbGame() library.Game {
	return library.Game{
		Name: "Hollow Knight", URL: "https://igdb/hk", Poster: "ip", Summary: "i", Rating: 91.5,
		AgeRating: "12", Trailers: []string{"t"}, Screenshots: []string{"a1"}, Genres: []string{"Platform"},
		Developer: "TC", Publisher: "TC", ReleaseDate: 2016, TimeToBeat: library.TimeToBeat{Main: 97200},
	}
}

func describe(t *testing.T, store *fakeStore, extras *fakeExtras) (library.Game, bool, error) {
	t.Helper()

	return NewCatalog(slog.New(slog.DiscardHandler), store, extras).DescribeApp(context.Background(), 367520)
}

func TestDescribeAppMergesFields(t *testing.T) {
	t.Parallel()

	game, found, err := describe(t,
		&fakeStore{answer{game: steamGame(), found: true}},
		&fakeExtras{answer{game: igdbGame(), found: true}})

	require.NoError(t, err)
	require.True(t, found)

	want := steamGame()
	want.Rating = 91.5
	want.TimeToBeat = library.TimeToBeat{Main: 97200}
	want.AgeRating = "12"
	want.Trailers = []string{"t"}
	want.Screenshots = []string{"h", "s1", "a1"}
	assert.Equal(t, want, game)
}

// Old apps may have no description, cover or companies in the store.
func TestDescribeAppFillsEmptySteamFields(t *testing.T) {
	t.Parallel()

	steam := library.Game{Name: "HK", SteamAppID: 367520}

	game, found, err := describe(t,
		&fakeStore{answer{game: steam, found: true}},
		&fakeExtras{answer{game: igdbGame(), found: true}})

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "HK", game.Name)
	assert.Equal(t, "i", game.Summary)
	assert.Equal(t, "ip", game.Poster)
	assert.Equal(t, "https://igdb/hk", game.URL)
	assert.Equal(t, "TC", game.Developer)
	assert.Equal(t, "TC", game.Publisher)
	assert.Equal(t, []string{"Platform"}, game.Genres)
	assert.Equal(t, int32(2016), game.ReleaseDate)
	assert.Equal(t, uint32(367520), game.SteamAppID)
}

func TestDescribeAppKeepsMetacriticWithoutIGDBRating(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ steam, igdb, want float32 }{
		"metacritic only": {87, 0, 87},
		"neither":         {0, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			steam, extras := steamGame(), igdbGame()
			steam.Rating, extras.Rating = tc.steam, tc.igdb

			game, _, err := describe(t,
				&fakeStore{answer{game: steam, found: true}},
				&fakeExtras{answer{game: extras, found: true}})

			require.NoError(t, err)
			assert.InDelta(t, tc.want, game.Rating, 1e-6)
		})
	}
}

// The IGDB client says "unknown" when it has no PEGI rating; the store's age stands then.
func TestDescribeAppKeepsSteamAgeWithoutPEGI(t *testing.T) {
	t.Parallel()

	steam, extras := steamGame(), igdbGame()
	steam.AgeRating, extras.AgeRating = "18+", "unknown"

	game, _, err := describe(t,
		&fakeStore{answer{game: steam, found: true}},
		&fakeExtras{answer{game: extras, found: true}})

	require.NoError(t, err)
	assert.Equal(t, "18+", game.AgeRating)
}

// IGDB only adds to the card: when it cannot, the card is the store's.
func TestDescribeAppSteamOnlyWhenIGDBFails(t *testing.T) {
	t.Parallel()

	for name, extras := range map[string]answer{
		"error":     {err: errors.New("igdb down")},
		"not found": {},
		"canceled":  {err: context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			game, found, err := describe(t,
				&fakeStore{answer{game: steamGame(), found: true}},
				&fakeExtras{extras})

			require.NoError(t, err)
			require.True(t, found)
			assert.Equal(t, steamGame(), game)
		})
	}
}

// What the store does not take for a game, IGDB is not asked about.
func TestDescribeAppSkipsIGDBWithoutSteamGame(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("store down")

	for name, store := range map[string]answer{
		"not a game": {},
		"store down": {err: storeErr},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			extras := &fakeExtras{answer{game: igdbGame(), found: true}}

			_, found, err := describe(t, &fakeStore{store}, extras)

			assert.False(t, found)
			require.ErrorIs(t, err, store.err)
			assert.Zero(t, extras.calls)
		})
	}
}
