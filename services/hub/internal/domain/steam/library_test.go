package steam_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// emptied empties database 12 once for the package: its tests run at once, and one that emptied
// it again took the keys another had just written.
var emptied sync.Once

// newRedis gives a client of database 12 of the test Redis, apart from the one the policy tests
// empty: go test runs packages at once. Each test keeps to its own accounts' keys.
func newRedis(t *testing.T) redisClient.RedisClient {
	t.Helper()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	ctx := context.Background()
	client, err := redisClient.New(ctx, &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: 12,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)

	emptied.Do(func() {
		keys, err := client.Keys(ctx, "*")
		require.NoError(t, err)

		if len(keys) > 0 {
			require.NoError(t, client.Del(ctx, keys...))
		}
	})

	t.Cleanup(func() { _ = client.Close() })

	return client
}

type countingAPI struct {
	lib   steam.Library
	err   error
	calls int
}

func (a *countingAPI) OwnedGames(context.Context, uint64) (steam.Library, error) {
	a.calls++
	return a.lib, a.err
}

// The library is asked from Steam once and then kept; a refresh asks again, though not twice
// within a minute; a Steam that fails keeps the library known.
func TestLibrariesKeepTheList(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	api := &countingAPI{lib: steam.Library{Visible: true, AppIDs: []uint32{620}}}
	libs := steam.NewLibraries(api, newRedis(t), time.Hour)

	lib, err := libs.Owned(ctx, 1, 111, false)
	require.NoError(t, err)
	assert.True(t, lib.Owns(620))

	_, err = libs.Owned(ctx, 1, 111, false)
	require.NoError(t, err)
	assert.Equal(t, 1, api.calls, "kept")

	_, err = libs.Owned(ctx, 1, 111, true)
	require.NoError(t, err)
	assert.Equal(t, 1, api.calls, "a refresh within a minute of the last ask is not sent")

	api.err = errors.New("down")
	_, err = libs.Owned(ctx, 1, 222, false)
	assert.Error(t, err, "another account is not known yet")
}

type failSetRedis struct {
	redisClient.RedisClient
	err error
}

func (f failSetRedis) Set(context.Context, string, any, time.Duration) error { return f.err }

func TestLibraries_CacheFallbacksAndErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	rdb := newRedis(t)
	api := &countingAPI{lib: steam.Library{Visible: true, AppIDs: []uint32{730}}}
	libs := steam.NewLibraries(api, rdb, time.Hour)

	// Corrupt cached JSON is ignored and re-fetched from Steam.
	require.NoError(t, rdb.Set(ctx, "steam:owned:1:333", "{not-json", time.Hour))
	lib, err := libs.Owned(ctx, 1, 333, false)
	require.NoError(t, err)
	assert.True(t, lib.Owns(730))

	// Refresh after minRefresh when Steam fails falls back to the cached copy.
	old := steam.Library{Visible: true, AppIDs: []uint32{440}, FetchedAt: time.Now().Add(-2 * time.Minute)}
	raw, err := json.Marshal(old)
	require.NoError(t, err)
	require.NoError(t, rdb.Set(ctx, "steam:owned:1:444", raw, time.Hour))

	api.err = errors.New("steam down")
	fallback, err := libs.Owned(ctx, 1, 444, true)
	require.NoError(t, err)
	assert.True(t, fallback.Owns(440))

	// Redis Set error propagates.
	api.err = nil
	_, err = steam.NewLibraries(api, failSetRedis{RedisClient: rdb, err: errors.New("redis write err")}, time.Hour).Owned(ctx, 1, 555, false)
	require.ErrorContains(t, err, "keep the Steam library")

	// Redis Get error propagates when client is closed.
	require.NoError(t, rdb.Close())
	_, err = steam.NewLibraries(api, rdb, time.Hour).Owned(ctx, 1, 666, false)
	require.ErrorContains(t, err, "read the Steam library")
}
