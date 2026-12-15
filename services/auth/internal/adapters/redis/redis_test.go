package redis_test

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	sessions "github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testDB is the only Redis database the tests use; it is emptied before each test.
const testDB = 15

// database lets one test at a time hold the test Redis: each one empties it first, and run in
// parallel they deleted and changed each other's sessions.
var database sync.Mutex

func newStorage(t *testing.T) (*sessions.Storage, redisClient.RedisClient) {
	t.Helper()

	addr := os.Getenv("AUTH_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("AUTH_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	database.Lock()
	t.Cleanup(database.Unlock)

	ctx := context.Background()
	client, err := redisClient.New(ctx, &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("AUTH_TEST_REDIS_PASSWORD"), DB: testDB,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	keys, err := client.Keys(ctx, "*")
	require.NoError(t, err)

	if len(keys) > 0 {
		require.NoError(t, client.Del(ctx, keys...))
	}

	return sessions.New(client), client
}

func create(t *testing.T, s *sessions.Storage, app int32, user int64, id string, ttl time.Duration) {
	t.Helper()

	key := account.SessionKey{AppID: app, UserID: user, SessionID: id}
	require.NoError(t, s.Create(context.Background(), key, "app", "203.0.113.4", "agent", "hash", "secret", time.Now().Add(ttl)))
}

func ids(list []account.Session) []string {
	out := make([]string, 0, len(list))
	for i := range list {
		s := &list[i]
		out = append(out, s.ID)
	}

	return out
}

func TestGetByParam_FindsUserSessionsAcrossApps(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	create(t, s, 1, 7, "s1", time.Hour)
	create(t, s, 2, 7, "s2", time.Hour)
	create(t, s, 1, 8, "other", time.Hour)

	got, err := s.GetByParam(context.Background(), account.SessionKey{UserID: 7})

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"s1", "s2"}, ids(got))
}

func TestGetByParam_FiltersByApp(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	create(t, s, 1, 7, "s1", time.Hour)
	create(t, s, 2, 7, "s2", time.Hour)

	got, err := s.GetByParam(context.Background(), account.SessionKey{UserID: 7, AppID: 2})

	require.NoError(t, err)
	assert.Equal(t, []string{"s2"}, ids(got))
}

func TestGetByID_UnknownIsNotFound(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	_, err := s.GetByID(context.Background(), account.SessionKey{AppID: 1, UserID: 7, SessionID: "missing"})

	assert.ErrorIs(t, err, account.ErrSessionNotFound, "got %v", err)
}

func TestGetBySessionID_FindsSession(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	create(t, s, 3, 9, "s9", time.Hour)

	got, err := s.GetBySessionID(context.Background(), "s9")

	require.NoError(t, err)
	assert.Equal(t, int64(9), got.UserID)
	assert.Equal(t, int32(3), got.AppID)

	_, err = s.GetBySessionID(context.Background(), "missing")
	assert.ErrorIs(t, err, account.ErrSessionNotFound, "got %v", err)
}

func TestRevoke_FindsSessionByID(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	create(t, s, 1, 7, "s1", time.Hour)

	require.NoError(t, s.Revoke(context.Background(), "s1"))

	got, err := s.GetBySessionID(context.Background(), "s1")
	require.NoError(t, err)
	assert.Equal(t, int32(2), got.Status)
	assert.ErrorIs(t, s.Revoke(context.Background(), "missing"), account.ErrSessionNotFound)
}

func TestGetByParam_DropsExpiredIndexMembers(t *testing.T) {
	t.Parallel()
	s, client := newStorage(t)
	create(t, s, 1, 7, "short", time.Second)
	create(t, s, 1, 7, "long", time.Hour)

	ctx := context.Background()

	require.Eventually(t, func() bool {
		_, err := s.GetBySessionID(ctx, "short")
		return errors.Is(err, account.ErrSessionNotFound)
	}, 5*time.Second, 100*time.Millisecond)

	got, err := s.GetByParam(ctx, account.SessionKey{UserID: 7})

	require.NoError(t, err)
	assert.Equal(t, []string{"long"}, ids(got))

	members, err := client.SMembers(ctx, "server_session_index:user_id:7")
	require.NoError(t, err)
	assert.Len(t, members, 1, "the expired session must leave the user index")
}

func TestTouch_UpdatesLastActivityAndKeepsTTL(t *testing.T) {
	t.Parallel()
	s, client := newStorage(t)
	create(t, s, 1, 7, "s1", time.Hour)

	ctx := context.Background()
	before, err := s.GetBySessionID(ctx, "s1")
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)

	require.NoError(t, s.Touch(ctx, "s1"))

	after, err := s.GetBySessionID(ctx, "s1")
	require.NoError(t, err)
	assert.True(t, after.UpdatedAt.After(*before.UpdatedAt))

	ttl, err := client.TTL(ctx, "server_session:app_id:1:user_id:7:session_id:s1")
	require.NoError(t, err)
	assert.Greater(t, ttl, 50*time.Minute)
}

func TestSessionCode_DoesNotUseKeys(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile("redis.go")
	require.NoError(t, err)
	assert.NotContains(t, string(src), ".Keys(", "sessions must be found through the index")
}

// Touch runs on every refresh, concurrently with Revoke: it must never rewrite the
// session record, or a revocation could be undone.
func TestTouch_DoesNotRewriteSessionRecord(t *testing.T) {
	t.Parallel()
	s, client := newStorage(t)
	create(t, s, 1, 7, "s1", time.Hour)

	ctx := context.Background()
	full := "server_session:app_id:1:user_id:7:session_id:s1"
	before, err := client.Get(ctx, full)
	require.NoError(t, err)

	require.NoError(t, s.Touch(ctx, "s1"))

	after, err := client.Get(ctx, full)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestNameDevice_DoesNotRewriteSessionRecord(t *testing.T) {
	t.Parallel()
	s, client := newStorage(t)
	create(t, s, 1, 7, "s1", time.Hour)

	ctx := context.Background()
	full := "server_session:app_id:1:user_id:7:session_id:s1"
	before, err := client.Get(ctx, full)
	require.NoError(t, err)

	require.NoError(t, s.NameDevice(ctx, "s1", "PixelCloud TV app"))

	after, err := client.Get(ctx, full)
	require.NoError(t, err)
	assert.Equal(t, before, after)

	got, err := s.GetBySessionID(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, "PixelCloud TV app", got.Device)

	require.NoError(t, s.Revoke(ctx, "s1"))
	_, err = client.Get(ctx, "server_session_device:s1")
	assert.ErrorIs(t, err, redisClient.Nil)
}

func TestTouch_AfterRevokeKeepsSessionRevoked(t *testing.T) {
	t.Parallel()
	s, client := newStorage(t)
	create(t, s, 1, 7, "s1", time.Hour)

	ctx := context.Background()
	require.NoError(t, s.Revoke(ctx, "s1"))

	require.NoError(t, s.Touch(ctx, "s1"))

	got, err := s.GetBySessionID(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, int32(2), got.Status)

	ttl, err := client.TTL(ctx, "server_session:app_id:1:user_id:7:session_id:s1")
	require.NoError(t, err)
	assert.LessOrEqual(t, ttl, 5*time.Minute)
}

// A user without live sessions is a normal case (never logged in, all expired): callers
// such as BlockUser must go on, so it is an empty result, not an error.
func TestGetByParam_UserWithoutSessionsIsEmpty(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	got, err := s.GetByParam(context.Background(), account.SessionKey{UserID: 404})

	require.NoError(t, err)
	assert.Empty(t, got)
}

// Two callbacks with the same state race: only one of them may get the session, or one OAuth
// answer logs in twice.
func TestGetOAuthSession_OnlyOneOfConcurrentCallersGetsIt(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	ctx := context.Background()

	const callers = 16

	for round := range 20 {
		state := "state-" + strconv.Itoa(round)
		require.NoError(t, s.SaveOAuthSession(ctx, 1, "github", "goth-session", state))

		var (
			wg  sync.WaitGroup
			got atomic.Int32
		)

		for range callers {
			wg.Go(func() {
				session, err := s.GetOAuthSession(ctx, "github", state)
				if err == nil {
					assert.Equal(t, account.OAuthSession{Session: "goth-session", AppID: 1}, session)
					got.Add(1)

					return
				}

				assert.ErrorIs(t, err, account.ErrSessionNotFound)
			})
		}

		wg.Wait()
		assert.Equal(t, int32(1), got.Load(), "round %d", round)
	}
}

func TestGetOAuthSession_UnknownStateIsNotFound(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	_, err := s.GetOAuthSession(context.Background(), "github", "never-saved")
	assert.ErrorIs(t, err, account.ErrSessionNotFound)
}

// Of exchanges of one refresh token at once exactly one rotates it; the rest are within the grace,
// and once it passes the old token is reused. A session from before rotation keeps its hash in
// the record, and that is the current one until the first exchange.
func TestRotateRefresh(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	create(t, s, 1, 7, "s1", time.Hour)

	ctx := context.Background()
	session, err := s.GetBySessionID(ctx, "s1")
	require.NoError(t, err)

	const callers = 16

	var wg sync.WaitGroup

	got := make([]account.RefreshRotation, callers)
	errs := make([]error, callers)

	for i := range callers {
		wg.Go(func() {
			got[i], errs[i] = s.RotateRefresh(ctx, session, session.RefreshToken, "next-"+strconv.Itoa(i), time.Hour, 200*time.Millisecond)
		})
	}

	wg.Wait()

	counts := map[account.RefreshRotation]int{}

	for i := range callers {
		require.NoError(t, errs[i])
		counts[got[i]]++
	}

	assert.Equal(t, map[account.RefreshRotation]int{account.RefreshRotated: 1, account.RefreshGrace: callers - 1}, counts)

	require.Eventually(t, func() bool {
		got, rotErr := s.RotateRefresh(ctx, session, session.RefreshToken, "late", time.Hour, 200*time.Millisecond)
		return rotErr == nil && got == account.RefreshReused
	}, 2*time.Second, 50*time.Millisecond, "past the grace the old token is reused")

	never, err := s.RotateRefresh(ctx, session, "never-issued", "x", time.Hour, time.Second)
	require.NoError(t, err)
	assert.Equal(t, account.RefreshReused, never)
}

// A user's session index lives as long as their longest session and no longer.
func TestCreate_IndexLivesAsLongAsTheLongestSession(t *testing.T) {
	t.Parallel()
	s, client := newStorage(t)

	create(t, s, 1, 9, "short", time.Hour)
	create(t, s, 1, 9, "long", 3*time.Hour)
	create(t, s, 1, 9, "middle", 2*time.Hour)

	ttl, err := client.TTL(context.Background(), "server_session_index:user_id:9")
	require.NoError(t, err)
	assert.Greater(t, ttl, 2*time.Hour+59*time.Minute)
	assert.LessOrEqual(t, ttl, 3*time.Hour+time.Second)
}
