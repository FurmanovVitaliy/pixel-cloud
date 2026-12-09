package redis_test

import (
	"context"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var redisTurn sync.Mutex

func newStorage(t *testing.T) (*redis.StationStorage, redisClient.RedisClient) {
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
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: 10,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)

	keys, err := client.Keys(ctx, "*")
	require.NoError(t, err)

	if len(keys) > 0 {
		require.NoError(t, client.Del(ctx, keys...))
	}

	t.Cleanup(func() { _ = client.Close() })

	return redis.NewStationStorage(client), client
}

func station(id string, lon, lat float64) stations.Station {
	return stations.Station{ID: id, Geo: stations.Geo{City: "c", Lon: lon, Lat: lat}, Load: stations.Load{PlayerSlots: 1}}
}

// A station leaves no key behind, and the list of stations needs no walk of the keyspace.
func TestStationStorage_DeleteLeavesNothing(t *testing.T) {
	t.Parallel()

	s, client := newStorage(t)
	ctx := context.Background()

	require.NoError(t, s.AddMetadata(ctx, station("a", 30, 60)))
	require.NoError(t, s.SetLibraryHash(ctx, "a", "h"))
	require.NoError(t, s.SetConnection(ctx, "a", true))
	require.NoError(t, s.SetAvailable(ctx, "a", true))
	require.NoError(t, s.AddMetadata(ctx, station("b", 31, 60)))
	// What an older hub left: a station in the connected set only.
	require.NoError(t, client.SAdd(ctx, "stations:connected", "legacy"))

	ids, err := s.ListStations(ctx)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"a", "b", "legacy"}, ids)

	require.NoError(t, s.DeleteMetadata(ctx, "a"))

	keys, err := client.Keys(ctx, "*")
	require.NoError(t, err)

	for _, key := range keys {
		members, _ := client.SMembers(ctx, key)
		assert.NotContains(t, members, "a", key)
		assert.NotContains(t, key, "stations:a:", "a key of the deleted station")
	}

	ids, err = s.ListStations(ctx)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"b", "legacy"}, ids)
}

// Only the connected and available stations among those asked about are ready, in their order;
// their places are read for just them.
func TestStationStorage_ReadyAndPositions(t *testing.T) {
	t.Parallel()

	s, _ := newStorage(t)
	ctx := context.Background()

	for _, st := range []stations.Station{station("a", 30, 60), station("b", 31, 60), station("c", 32, 60)} {
		require.NoError(t, s.AddMetadata(ctx, st))
		require.NoError(t, s.SetConnection(ctx, st.ID, true))
	}

	require.NoError(t, s.SetAvailable(ctx, "a", true))
	require.NoError(t, s.SetAvailable(ctx, "c", true))

	ready, err := s.ReadyStations(ctx, []string{"c", "b", "a", "unknown"})
	require.NoError(t, err)
	assert.Equal(t, []string{"c", "a"}, ready)

	none, err := s.ReadyStations(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, none)

	positions, err := s.Positions(ctx, []string{"a", "unknown"})
	require.NoError(t, err)
	require.Contains(t, positions, "a")
	assert.InDelta(t, 30, positions["a"].Longitude, 1e-4)
	assert.NotContains(t, positions, "unknown")
}

// A station comes back with its place, load, hash and state; a place written again leaves the
// load alone, and a load written again the place.
func TestStationStorage_GetStation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s, _ := newStorage(t)

	st := stations.Station{
		ID:   "s1",
		Geo:  stations.Geo{Country: "DE", Region: "HE", City: "Frankfurt", Timezone: "Europe/Berlin", Lon: 8.68, Lat: 50.11},
		Load: stations.Load{CPU: 10, RAM: 20, GPU: 30, NET: 40, PlayerSlots: 2},
	}
	require.NoError(t, s.AddMetadata(ctx, st))
	require.NoError(t, s.SetLibraryHash(ctx, "s1", "h1"))
	require.NoError(t, s.SetConnection(ctx, "s1", true))
	require.NoError(t, s.SetAvailable(ctx, "s1", true))

	got, err := s.GetStation(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, st.Geo.City, got.Geo.City)
	assert.InDelta(t, st.Geo.Lon, got.Geo.Lon, 1e-3)
	assert.InDelta(t, st.Geo.Lat, got.Geo.Lat, 1e-3)
	assert.Equal(t, st.Load, got.Load)
	assert.Equal(t, "h1", got.LibraryHash)
	assert.True(t, got.Connected)
	assert.True(t, got.Available)

	require.NoError(t, s.SetLoad(ctx, "s1", stations.Load{CPU: 50, PlayerSlots: 1}))
	require.NoError(t, s.SetLocation(ctx, stations.Station{ID: "s1", Geo: stations.Geo{City: "Berlin", Lon: 13.4, Lat: 52.5}}))
	require.NoError(t, s.SetAvailable(ctx, "s1", false))

	got, err = s.GetStation(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, "Berlin", got.Geo.City)
	assert.Equal(t, stations.Load{CPU: 50, PlayerSlots: 1}, got.Load)
	assert.False(t, got.Available)

	_, err = s.GetStation(ctx, "nobody")
	require.ErrorIs(t, err, redis.ErrFailedToGetStationGame)
}

// With Redis down every call fails rather than answering empty.
func TestStationStorage_RedisDown(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := redis.NewStationStorage(closedClient(t))
	st := station("s1", 1, 1)

	require.Error(t, s.AddMetadata(ctx, st))
	require.Error(t, s.SetLocation(ctx, st))
	require.Error(t, s.SetLoad(ctx, "s1", st.Load))
	require.Error(t, s.SetLibraryHash(ctx, "s1", "h"))
	require.Error(t, s.SetConnection(ctx, "s1", true))
	require.Error(t, s.SetConnection(ctx, "s1", false))
	require.Error(t, s.SetAvailable(ctx, "s1", true))
	require.Error(t, s.DeleteMetadata(ctx, "s1"))

	_, err := s.ListStations(ctx)
	require.Error(t, err)

	_, err = s.ReadyStations(ctx, []string{"s1"})
	require.Error(t, err)

	_, err = s.Positions(ctx, []string{"s1"})
	require.Error(t, err)

	_, err = s.GetStation(ctx, "s1")
	require.Error(t, err)

	_, err = redis.NewLimit(closedClient(t), "x", 1, time.Second).Allow(ctx, "a")
	require.Error(t, err)
}

// No ids, no positions: Redis is not asked.
func TestStationStorage_PositionsOfNone(t *testing.T) {
	t.Parallel()

	got, err := redis.NewStationStorage(closedClient(t)).Positions(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)

	ready, err := redis.NewStationStorage(closedClient(t)).ReadyStations(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, ready)
}
