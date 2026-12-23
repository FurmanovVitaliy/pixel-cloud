package stats_test

import (
	"context"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stats"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRedis is database 0 of the test Redis, which no other package of the hub uses; the tests
// use players of their own instead of emptying it.
func newRedis(t *testing.T) redisClient.RedisClient {
	t.Helper()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	client, err := redisClient.New(context.Background(), &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"),
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	return client
}

// players are two ids no other run of the test has used.
func players() (int64, int64) {
	first := time.Now().UnixNano()
	return first, first + 1
}

// A session counts for its player and, when someone hosts the station, for the host: hours,
// sessions, the favorite game, the last session, the guests.
func TestRecord_PlayerAndHost(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := stats.New(newRedis(t))
	alice, bob := players()
	ended := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	require.NoError(t, s.Record(ctx, stats.Session{PlayerID: alice, HostID: bob, GameID: "doom", Played: 2 * time.Hour, EndedAt: ended}))
	require.NoError(t, s.Record(ctx, stats.Session{PlayerID: alice, HostID: bob, GameID: "quake", Played: time.Hour, EndedAt: ended.Add(time.Hour)}))
	require.NoError(t, s.Record(ctx, stats.Session{PlayerID: bob, HostID: bob, GameID: "quake", Played: time.Hour}))
	require.NoError(t, s.Record(ctx, stats.Session{PlayerID: alice, GameID: "zero"}), "nobody was connected: not counted")
	require.NoError(t, s.Record(ctx, stats.Session{PlayerID: alice, GameID: "solo", Played: time.Minute, EndedAt: ended.Add(2 * time.Hour)}))

	a, err := s.Get(ctx, alice)
	require.NoError(t, err)
	assert.Equal(t, 3*time.Hour+time.Minute, a.Played)
	assert.Equal(t, int64(3), a.Sessions)
	assert.Equal(t, "doom", a.FavoriteGame)
	assert.Equal(t, map[string]int64{"doom": (2 * time.Hour).Milliseconds(), "quake": time.Hour.Milliseconds(), "solo": time.Minute.Milliseconds()}, a.GamePlayedMS)
	assert.Equal(t, &stats.Last{GameID: "solo", Played: time.Minute.Milliseconds(), EndedAt: ended.Add(2 * time.Hour)}, a.Last)
	assert.Zero(t, a.Hosted)
	assert.Equal(t, int64(3+10), a.Points, "3 h and the first session")

	b, err := s.Get(ctx, bob)
	require.NoError(t, err)
	assert.Equal(t, 4*time.Hour, b.Hosted, "their own session on their station too")
	assert.Equal(t, int64(1), b.Guests, "not themselves")
}

// Games played as long go by name, so the favorite does not change from one look to the next; a
// player without sessions gets zeros, and a last session that does not read is left out.
func TestGet_TiesAndNothing(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newRedis(t)
	s := stats.New(client)
	alice, bob := players()

	require.NoError(t, s.Record(ctx, stats.Session{PlayerID: alice, GameID: "b", Played: time.Hour}))
	require.NoError(t, s.Record(ctx, stats.Session{PlayerID: alice, GameID: "a", Played: time.Hour}))

	a, err := s.Get(ctx, alice)
	require.NoError(t, err)
	assert.Equal(t, "a", a.FavoriteGame)

	none, err := s.Get(ctx, bob)
	require.NoError(t, err)
	assert.Equal(t, stats.Summary{Badges: stats.Badges(stats.Summary{})}, none)

	require.NoError(t, client.Set(ctx, "stats:last:"+itoa(bob), "not json", time.Minute))
	none, err = s.Get(ctx, bob)
	require.NoError(t, err)
	assert.Nil(t, none.Last)
}

// With Redis down a session is not counted and a summary is not given.
func TestStats_RedisDown(t *testing.T) {
	t.Parallel()

	client := newRedis(t)
	require.NoError(t, client.Close())

	s := stats.New(client)
	require.Error(t, s.Record(context.Background(), stats.Session{PlayerID: 1, Played: time.Hour}))

	_, err := s.Get(context.Background(), 1)
	require.Error(t, err)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
