package redis_test

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	goredis "github.com/go-redis/redis/v8"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newLibrary(t *testing.T) *redis.LibraryStorage {
	t.Helper()

	_, client := newStorage(t)

	return redis.NewLibraryStorage(client)
}

// A card comes back as it was added, by id and in the list; a name with a colon too.
func TestLibraryStorage_ACardComesBack(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newLibrary(t)
	game := library.Game{
		ID: library.NamedGameID("Halo: Reach"), Name: "Halo: Reach", URL: "u", Poster: "p", Platform: "linux",
		Rating: 8.5, Summary: "s", Trailers: []string{"t"}, Screenshots: []string{"a"}, Genres: []string{"g"},
		ReleaseDate: 2010, AgeRating: "M", Publisher: "pub", Developer: "dev",
	}
	require.NoError(t, s.AddGame(ctx, game))

	got, err := s.Game(ctx, game.ID)
	require.NoError(t, err)
	assert.Equal(t, game, got)

	all, err := s.Games(ctx)
	require.NoError(t, err)
	assert.Equal(t, []library.Game{game}, all)

	id, ok, err := s.ExistsGame(ctx, "Halo: Reach")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, game.ID, id)

	// A second card of the name changes nothing.
	require.NoError(t, s.AddGame(ctx, library.Game{ID: "other", Name: "Halo: Reach"}))
	all, err = s.Games(ctx)
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

// closedClient is a Redis client that has been closed: every call fails, as with Redis down.
func closedClient(t *testing.T) redisClient.RedisClient {
	t.Helper()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	broken, err := redisClient.New(context.Background(), &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: 10,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 1,
	})
	require.NoError(t, err)
	require.NoError(t, broken.Close())

	return broken
}

// Steam games are one game by their app id, two of one name included; a name a station gave a
// game is remembered with its catalog name.
func TestLibraryStorage_SteamGamesAndCatalogNames(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newLibrary(t)

	first := library.Game{ID: library.SteamGameID(10), Name: "Doom", SteamAppID: 10}
	first.TimeToBeat = library.TimeToBeat{Main: 1200, Extras: 2600, Complete: 5000}
	second := library.Game{ID: library.SteamGameID(20), Name: "Doom", SteamAppID: 20}

	require.NoError(t, s.AddGame(ctx, first))
	require.NoError(t, s.AddGame(ctx, second))

	id, ok, err := s.ExistsSteamGame(ctx, 20)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, second.ID, id)

	_, ok, err = s.ExistsSteamGame(ctx, 30)
	require.NoError(t, err)
	assert.False(t, ok)

	got, err := s.Game(ctx, first.ID)
	require.NoError(t, err)
	assert.Equal(t, uint32(10), got.SteamAppID)
	assert.Equal(t, first.TimeToBeat, got.TimeToBeat)

	_, ok, err = s.CatalogName(ctx, "doom_folder")
	require.NoError(t, err)
	assert.False(t, ok)

	require.NoError(t, s.RememberCatalogName(ctx, "doom_folder", "DOOM"))
	name, ok, err := s.CatalogName(ctx, "doom_folder")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "DOOM", name)

	_, ok, err = s.ExistsGame(ctx, "Nothing")
	require.NoError(t, err)
	assert.False(t, ok)
}

// DropAll deletes every card and its indexes; the catalog names stay. An empty library is
// dropped as well.
func TestLibraryStorage_DropAll(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	_, client := newStorage(t)
	s := redis.NewLibraryStorage(client)

	n, err := s.DropAll(ctx)
	require.NoError(t, err)
	assert.Zero(t, n)

	require.NoError(t, s.AddGame(ctx, library.Game{ID: "a", Name: "A", Genres: []string{"g"}}))
	require.NoError(t, s.AddGame(ctx, library.Game{ID: "b", Name: "B", SteamAppID: 7}))
	require.NoError(t, s.RememberCatalogName(ctx, "a_folder", "A"))

	n, err = s.DropAll(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	keys, err := client.Keys(ctx, "*")
	require.NoError(t, err)
	assert.Len(t, keys, 1, "only the catalog name: %v", keys)

	all, err := s.Games(ctx)
	require.NoError(t, err)
	assert.Empty(t, all)
}

// A game the library does not have is ErrGameNotFound; a record without its details is left out
// of the list and not found by id.
func TestLibraryStorage_MissingAndDamaged(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	_, client := newStorage(t)
	s := redis.NewLibraryStorage(client)

	_, err := s.Game(ctx, "nope")
	require.ErrorIs(t, err, library.ErrGameNotFound)

	_, err = client.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.HSet(ctx, "games:all", "broken", "Broken")
		return nil
	})
	require.NoError(t, err)

	all, err := s.Games(ctx)
	require.NoError(t, err)
	assert.Empty(t, all)

	_, err = s.Game(ctx, "broken")
	require.ErrorIs(t, err, library.ErrGameNotFound)

	// A card of an older hub has no name of its own: the indexed one is given.
	_, err = client.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.HSet(ctx, "games:broken:details", "url", "u", "rating", "x", "release_date", "y")
		return nil
	})
	require.NoError(t, err)

	got, err := s.Game(ctx, "broken")
	require.NoError(t, err)
	assert.Equal(t, library.Game{ID: "broken", Name: "Broken", URL: "u", Genres: []string{}, Trailers: []string{}, Screenshots: []string{}}, got)
}

// With Redis down every call fails rather than answering empty.
func TestLibraryStorage_RedisDown(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := redis.NewLibraryStorage(closedClient(t))

	_, err := s.Games(ctx)
	require.Error(t, err)

	_, err = s.Game(ctx, "a")
	require.Error(t, err)
	require.NotErrorIs(t, err, library.ErrGameNotFound)

	_, _, err = s.ExistsGame(ctx, "a")
	require.Error(t, err)

	require.Error(t, s.AddGame(ctx, library.Game{ID: "a", Name: "A"}))

	_, _, err = s.CatalogName(ctx, "a")
	require.Error(t, err)

	require.Error(t, s.RememberCatalogName(ctx, "a", "A"))

	_, _, err = s.ExistsSteamGame(ctx, 1)
	require.Error(t, err)

	_, err = s.DropAll(ctx)
	require.Error(t, err)
}
