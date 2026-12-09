package redis_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	sessions "github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
)

var errDown = errors.New("redis is down")

// flaky is the test Redis with failures: the methods named in methods fail, and Get fails for a
// key holding getKey.
type flaky struct {
	redisClient.RedisClient

	methods map[string]bool
	getKey  string
	// setKey fails Set for a key holding it.
	setKey string
}

func (f *flaky) Get(ctx context.Context, key string) (string, error) {
	if f.getKey != "" && strings.Contains(key, f.getKey) {
		return "", errDown
	}

	return f.RedisClient.Get(ctx, key)
}

func (f *flaky) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	if f.methods["Set"] || f.setKey != "" && strings.Contains(key, f.setKey) {
		return errDown
	}

	return f.RedisClient.Set(ctx, key, value, ttl)
}

func (f *flaky) TTL(ctx context.Context, key string) (time.Duration, error) {
	if f.methods["TTL"] {
		return 0, errDown
	}

	return f.RedisClient.TTL(ctx, key)
}

func (f *flaky) Del(ctx context.Context, keys ...string) error {
	if f.methods["Del"] {
		return errDown
	}

	return f.RedisClient.Del(ctx, keys...)
}

func (f *flaky) SMembers(ctx context.Context, key string) ([]string, error) {
	if f.methods["SMembers"] {
		return nil, errDown
	}

	return f.RedisClient.SMembers(ctx, key)
}

func (f *flaky) SRem(ctx context.Context, key string, members ...any) error {
	if f.methods["SRem"] {
		return errDown
	}

	return f.RedisClient.SRem(ctx, key, members...)
}

func (f *flaky) TxPipelined(ctx context.Context, fn func(redis.Pipeliner) error) ([]redis.Cmder, error) {
	if f.methods["TxPipelined"] {
		return nil, errDown
	}

	return f.RedisClient.TxPipelined(ctx, fn)
}

func (f *flaky) Eval(ctx context.Context, script string, keys []string, args ...any) (any, error) {
	if f.methods["Eval"] {
		return nil, errDown
	}

	return f.RedisClient.Eval(ctx, script, keys, args...)
}

// open stores a session of user 1 in app 1 and returns its id.
func open(t *testing.T, s *sessions.Storage, id string) {
	t.Helper()

	key := account.SessionKey{AppID: 1, UserID: 1, SessionID: id}
	require.NoError(t, s.Create(context.Background(), key, "site", "Firefox", "DE", "hash", "secret", time.Now().Add(time.Hour)))
}

// Every read and write a session makes fails as the storage's internal error when Redis does.
func TestSessions_RedisFailures(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	f := &flaky{RedisClient: client, methods: map[string]bool{}}
	s := sessions.New(f)

	open(t, s, "s1")

	check := func(name string, err error) {
		t.Helper()
		require.ErrorIs(t, err, account.ErrInternal, name)
	}

	for _, key := range []string{"server_session_index", "server_session:app_id", "server_session_device", "server_session_activity"} {
		f.getKey = key
		_, err := s.GetBySessionID(ctx, "s1")
		check("GetBySessionID "+key, err)

		if key == "server_session_index" {
			check("Touch "+key, s.Touch(ctx, "s1")) // Touch reads the index, never the record
		}

		check("NameDevice "+key, s.NameDevice(ctx, "s1", "Chrome"))
		check("Revoke "+key, s.Revoke(ctx, "s1"))
	}

	f.getKey = ""
	_, err := s.GetByParam(ctx, account.SessionKey{UserID: 1})
	require.NoError(t, err)

	f.getKey = "server_session:app_id"
	_, err = s.GetByParam(ctx, account.SessionKey{UserID: 1})
	check("GetByParam load", err)

	f.getKey = ""

	f.methods["SMembers"] = true
	_, err = s.GetByParam(ctx, account.SessionKey{UserID: 1})
	check("GetByParam index", err)

	f.methods["TTL"] = true

	check("Touch ttl", s.Touch(ctx, "s1"))
	check("NameDevice ttl", s.NameDevice(ctx, "s1", "Chrome"))

	f.methods["Set"] = true
	f.methods["TTL"] = false

	check("Touch set", s.Touch(ctx, "s1"))
	check("NameDevice set", s.NameDevice(ctx, "s1", "Chrome"))
	check("Revoke set", s.Revoke(ctx, "s1"))
	check("SaveOAuthSession", s.SaveOAuthSession(ctx, 1, "github", "x", "state"))
	check("SaveTvLogin", s.SaveTvLogin(ctx, tvlogin.Ticket{UserCode: "U", DeviceCode: "D", ExpiresAt: time.Now().Add(time.Minute)}))

	f.methods["TxPipelined"] = true

	check("Create", s.Create(ctx, account.SessionKey{AppID: 1, UserID: 1, SessionID: "s2"}, "", "", "", "", "", time.Now().Add(time.Hour)))
	_, err = s.GetOAuthSession(ctx, "github", "state")
	check("GetOAuthSession", err)

	f.methods["Eval"] = true
	_, err = s.RotateRefresh(ctx, account.Session{ID: "s1"}, "a", "b", time.Hour, time.Second)
	check("RotateRefresh", err)
}

// A revoked session's device name that does not go away does not undo the revocation.
func TestRevoke_KeepsGoingWithoutTheDeviceName(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	f := &flaky{RedisClient: client, methods: map[string]bool{"Del": true}}
	s := sessions.New(f)

	open(t, s, "s1")
	require.NoError(t, s.Revoke(ctx, "s1"))

	got, err := s.GetBySessionID(ctx, "s1")
	require.NoError(t, err)
	assert.NotZero(t, got.Status)
}

// An expired session index member that does not go away is only logged.
func TestGetByParam_KeepsGoingWithoutDroppingAnExpiredMember(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	f := &flaky{RedisClient: client, methods: map[string]bool{"SRem": true}}
	s := sessions.New(f)

	require.NoError(t, client.SAdd(ctx, "server_session_index:user_id:1", "server_session:app_id:1:user_id:1:session_id:gone"))

	list, err := s.GetByParam(ctx, account.SessionKey{UserID: 1})
	require.NoError(t, err)
	assert.Empty(t, list)
}

// A session without its key's parts, a damaged record or one already gone is refused as such.
func TestSessions_Refusals(t *testing.T) {
	t.Parallel()

	s, client := newStorage(t)
	ctx := context.Background()

	_, err := s.GetByID(ctx, account.SessionKey{UserID: 1, SessionID: "s1"})
	require.ErrorIs(t, err, account.ErrAppIDNotSpecified)

	_, err = s.GetByParam(ctx, account.SessionKey{})
	require.ErrorIs(t, err, account.ErrInternal)

	require.ErrorIs(t, s.Touch(ctx, "gone"), account.ErrSessionNotFound)
	require.ErrorIs(t, s.NameDevice(ctx, "gone", "Chrome"), account.ErrSessionNotFound)
	require.ErrorIs(t, s.Revoke(ctx, "gone"), account.ErrSessionNotFound)
	require.NoError(t, s.NameDevice(ctx, "gone", ""), "no name, nothing to do")

	open(t, s, "s1")
	require.NoError(t, s.NameDevice(ctx, "s1", "Firefox"), "the name it has")

	// A record whose time is up but whose index is still there.
	require.NoError(t, client.Set(ctx, "server_session:app_id:1:user_id:1:session_id:s1", `{"id":"s1","uid":1,"aid":1}`, 0))
	require.ErrorIs(t, s.Touch(ctx, "s1"), account.ErrSessionNotFound)
	require.ErrorIs(t, s.NameDevice(ctx, "s1", "Chrome"), account.ErrSessionNotFound)

	require.NoError(t, client.Set(ctx, "server_session:app_id:1:user_id:1:session_id:s1", "not json", time.Hour))
	_, err = s.GetBySessionID(ctx, "s1")
	require.ErrorIs(t, err, account.ErrInternal)
	require.ErrorIs(t, s.NameDevice(ctx, "s1", "Chrome"), account.ErrInternal)
	require.ErrorIs(t, s.Revoke(ctx, "s1"), account.ErrInternal)

	// A refresh token with no time left is reused whatever it is.
	rotation, err := s.RotateRefresh(ctx, account.Session{ID: "s1"}, "a", "b", 0, time.Second)
	require.NoError(t, err)
	assert.Equal(t, account.RefreshReused, rotation)

	// An OAuth state whose record is damaged.
	require.NoError(t, client.Set(ctx, "oauth_session:github:bad", "not json", time.Minute))
	_, err = s.GetOAuthSession(ctx, "github", "bad")
	require.ErrorIs(t, err, account.ErrInternal)
}

// A TV ticket is found by both its codes until it expires; a damaged one, or a short code that
// names another ticket, is not found.
func TestTvLogin(t *testing.T) {
	t.Parallel()

	s, client := newStorage(t)
	ctx := context.Background()

	ticket := tvlogin.Ticket{UserCode: "ABCDEFGH", DeviceCode: "device-1", AppID: 1, ExpiresAt: time.Now().Add(time.Minute)}
	require.NoError(t, s.SaveTvLogin(ctx, ticket))

	got, err := s.TvLogin(ctx, "device-1")
	require.NoError(t, err)
	assert.Equal(t, "ABCDEFGH", got.UserCode)

	got, err = s.TvLoginByUserCode(ctx, "ABCDEFGH")
	require.NoError(t, err)
	assert.Equal(t, "device-1", got.DeviceCode)

	_, err = s.TvLogin(ctx, "nope")
	require.ErrorIs(t, err, account.ErrSessionNotFound)
	_, err = s.TvLoginByUserCode(ctx, "NOPENOPE")
	require.ErrorIs(t, err, account.ErrSessionNotFound)

	require.ErrorIs(t, s.SaveTvLogin(ctx, tvlogin.Ticket{UserCode: "OLD", DeviceCode: "old", ExpiresAt: time.Now().Add(-time.Second)}),
		account.ErrSessionNotFound, "an expired ticket is not kept")

	// The short code of another ticket.
	require.NoError(t, client.Set(ctx, "tv_login_code:OTHER", "device-1", time.Minute))
	_, err = s.TvLoginByUserCode(ctx, "OTHER")
	require.ErrorIs(t, err, account.ErrSessionNotFound)

	// A ticket whose time is up but whose key Redis has not dropped yet.
	require.NoError(t, client.Set(ctx, "tv_login:late", `{"userCode":"LATE","deviceCode":"late","expiresAt":"2020-01-01T00:00:00Z"}`, time.Minute))
	_, err = s.TvLogin(ctx, "late")
	require.ErrorIs(t, err, account.ErrSessionNotFound)

	require.NoError(t, client.Set(ctx, "tv_login:bad", "not json", time.Minute))
	_, err = s.TvLogin(ctx, "bad")
	require.ErrorIs(t, err, account.ErrInternal)

	f := &flaky{RedisClient: client, methods: map[string]bool{}, getKey: "tv_login"}
	broken := sessions.New(f)
	_, err = broken.TvLogin(ctx, "device-1")
	require.ErrorIs(t, err, account.ErrInternal)
	_, err = broken.TvLoginByUserCode(ctx, "ABCDEFGH")
	require.ErrorIs(t, err, account.ErrInternal)

	f.getKey = ""
	f.setKey = "tv_login_code"

	require.ErrorIs(t, broken.SaveTvLogin(ctx, ticket), account.ErrInternal, "the short code")

	f.getKey = "tv_login:device"
	_, err = broken.TvLoginByUserCode(ctx, "ABCDEFGH")
	require.ErrorIs(t, err, account.ErrInternal, "the ticket of the code")
}

// The failed logins of an email count in Redis: none, some, the limit for the rest of the window.
func TestLoginLimit(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	limit := sessions.NewLoginLimit(client, []byte("key"), 2, time.Minute)

	wait, err := limit.Wait(ctx, "a@example.com")
	require.NoError(t, err)
	assert.Zero(t, wait)

	require.NoError(t, limit.Failed(ctx, "a@example.com"))
	wait, err = limit.Wait(ctx, "a@example.com")
	require.NoError(t, err)
	assert.Zero(t, wait, "under the limit")

	require.NoError(t, limit.Failed(ctx, "a@example.com"))
	wait, err = limit.Wait(ctx, "a@example.com")
	require.NoError(t, err)
	assert.InDelta(t, time.Minute.Seconds(), wait.Seconds(), 2)

	keys, err := client.Keys(ctx, "login_failures:*")
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.NotContains(t, keys[0], "example.com", "Redis holds no email")

	// A count that lost its expiry waits the whole window; one that does not parse waits nothing.
	require.NoError(t, client.Set(ctx, keys[0], "5", 0))
	wait, err = limit.Wait(ctx, "a@example.com")
	require.NoError(t, err)
	assert.Equal(t, time.Minute, wait)

	require.NoError(t, client.Set(ctx, keys[0], "x", time.Minute))
	wait, err = limit.Wait(ctx, "a@example.com")
	require.NoError(t, err)
	assert.Zero(t, wait)

	require.NoError(t, limit.Reset(ctx, "a@example.com"))
	keys, err = client.Keys(ctx, "login_failures:*")
	require.NoError(t, err)
	assert.Empty(t, keys)
}

func TestLoginLimit_RedisFailures(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	f := &flaky{RedisClient: client, methods: map[string]bool{}}
	limit := sessions.NewLoginLimit(f, []byte("key"), 1, time.Minute)

	require.NoError(t, limit.Failed(ctx, "a@example.com"))

	f.methods["TTL"] = true
	_, err := limit.Wait(ctx, "a@example.com")
	require.ErrorIs(t, err, account.ErrInternal)

	f.getKey = "login_failures"
	_, err = limit.Wait(ctx, "a@example.com")
	require.ErrorIs(t, err, account.ErrInternal)

	f.methods["TxPipelined"] = true

	require.ErrorIs(t, limit.Failed(ctx, "a@example.com"), account.ErrInternal)

	f.methods["Del"] = true

	require.ErrorIs(t, limit.Reset(ctx, "a@example.com"), account.ErrInternal)
}
