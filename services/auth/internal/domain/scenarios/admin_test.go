package scenarios_test

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/postgres"
	sessions "github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/admin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// database lets one test at a time hold the test Postgres and Redis: each one rebuilds them first.
var database sync.Mutex

type adminFixture struct {
	admin    *AdminService
	users    *postgres.Storage
	sessions *sessions.Storage
}

// newAdmin is the admin service on a fresh database and Redis from AUTH_TEST_POSTGRES_DSN and
// AUTH_TEST_REDIS_ADDR; without them the test is skipped.
func newAdmin(t *testing.T) adminFixture {
	t.Helper()

	dsn, addr := os.Getenv("AUTH_TEST_POSTGRES_DSN"), os.Getenv("AUTH_TEST_REDIS_ADDR")
	if dsn == "" || addr == "" {
		t.Skip("AUTH_TEST_POSTGRES_DSN or AUTH_TEST_REDIS_ADDR is not set")
	}

	database.Lock()
	t.Cleanup(database.Unlock)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;")
	require.NoError(t, err)
	files, err := filepath.Glob("../../../migrations/*.up.sql")
	require.NoError(t, err)
	// By number, not as strings: 10_ comes after 9_, not after 1_.
	sort.Slice(files, func(i, j int) bool { return migrationNumber(files[i]) < migrationNumber(files[j]) })

	for _, f := range files {
		sql, readFileErr := os.ReadFile(f)
		require.NoError(t, readFileErr)
		_, readFileErr = pool.Exec(ctx, string(sql))
		require.NoError(t, readFileErr, f)
	}

	codec, err := postgres.NewEmailCodec(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	require.NoError(t, err)

	users := postgres.New(pool, codec)

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)
	client, err := redisClient.New(ctx, &redisClient.Config{
		Host: host, Port: port, DB: 14,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	keys, err := client.Keys(ctx, "*")
	require.NoError(t, err)

	if len(keys) > 0 {
		require.NoError(t, client.Del(ctx, keys...))
	}

	store := sessions.New(client)
	log := slog.New(slog.DiscardHandler)

	return adminFixture{admin: NewAdmin(log, users, store, users), users: users, sessions: store}
}

func (f adminFixture) user(t *testing.T, email string, role int32) account.User {
	t.Helper()

	ctx := context.Background()
	require.NoError(t, f.users.Register(ctx, email, email[:3], "hash", "", "local"))

	if role != 0 {
		require.NoError(t, f.users.SetRole(ctx, email, role))
	}

	u, err := f.users.UserByEmail(ctx, email)
	require.NoError(t, err)

	return u
}

func (f adminFixture) login(t *testing.T, userID int64, id string) {
	t.Helper()

	require.NoError(t, f.sessions.Create(context.Background(), account.SessionKey{AppID: 1, UserID: userID, SessionID: id},
		"pixel-cloud", "Firefox on Linux", "DE", "hash", "secret", time.Now().Add(time.Hour)))
}

func live(t *testing.T, f adminFixture, userID int64) int {
	t.Helper()

	list, err := f.sessions.GetByParam(context.Background(), account.SessionKey{UserID: userID})
	require.NoError(t, err)

	n := 0

	for i := range list {
		s := &list[i]
		if s.Status == 0 {
			n++
		}
	}

	return n
}

func TestAdmin_UsersAndSessions(t *testing.T) {
	t.Parallel()
	f := newAdmin(t)
	ctx := context.Background()
	owner := f.user(t, "owner@example.com", 1)
	bob := f.user(t, "bob@example.com", 0)
	f.login(t, bob.ID, "s-bob")
	f.login(t, owner.ID, "s-owner")

	users, next, err := f.admin.Users(ctx, admin.Page{})
	require.NoError(t, err)
	require.Len(t, users, 2)
	assert.Zero(t, next, "one page holds both")

	// A page of one, then the next: the owner, then bob, and no page after.
	first, next, err := f.admin.Users(ctx, admin.Page{Size: 1})
	require.NoError(t, err)
	require.Len(t, first, 1)
	assert.Equal(t, owner.ID, next)

	second, next, err := f.admin.Users(ctx, admin.Page{AfterID: next, Size: 1})
	require.NoError(t, err)
	require.Len(t, second, 1)
	assert.Equal(t, bob.ID, second[0].ID)
	assert.Zero(t, next)

	bobs, next, err := f.admin.LoginSessions(ctx, admin.Page{AfterID: owner.ID, Size: 1})
	require.NoError(t, err)
	require.Len(t, bobs, 1)
	assert.Equal(t, "s-bob", bobs[0].ID)
	assert.Zero(t, next)
	assert.Equal(t, "owner@example.com", users[0].Email)
	assert.Equal(t, int32(1), users[0].Role)

	logins, _, err := f.admin.LoginSessions(ctx, admin.Page{})
	require.NoError(t, err)
	require.Len(t, logins, 2)

	got := map[string]int64{}
	for _, s := range logins {
		got[s.ID] = s.UserID
		assert.Equal(t, "DE", s.Country)
	}

	assert.Equal(t, map[string]int64{"s-bob": bob.ID, "s-owner": owner.ID}, got)

	require.NoError(t, f.admin.RevokeLoginSession(ctx, "s-bob"))
	assert.Equal(t, 0, live(t, f, bob.ID))
	assert.ErrorIs(t, f.admin.RevokeLoginSession(ctx, "nope"), ErrSessionNotFound)
}

// Blocking ends the user's logins; unblocking lets them log in again.
func TestAdmin_SetBlocked(t *testing.T) {
	t.Parallel()
	f := newAdmin(t)
	ctx := context.Background()
	bob := f.user(t, "bob@example.com", 0)
	f.login(t, bob.ID, "s-1")
	f.login(t, bob.ID, "s-2")

	require.NoError(t, f.admin.SetBlocked(ctx, bob.ID, true))
	u, err := f.users.UserByID(ctx, bob.ID)
	require.NoError(t, err)
	assert.True(t, u.IsBlocked)
	assert.Equal(t, 0, live(t, f, bob.ID))

	require.NoError(t, f.admin.SetBlocked(ctx, bob.ID, false))
	u, err = f.users.UserByID(ctx, bob.ID)
	require.NoError(t, err)
	assert.False(t, u.IsBlocked)

	assert.ErrorIs(t, f.admin.SetBlocked(ctx, 4242, true), ErrUserNotFound)
}

func TestAdmin_Invites(t *testing.T) {
	t.Parallel()
	f := newAdmin(t)
	ctx := context.Background()
	id, code, expires, err := f.admin.CreateInvite(ctx, 1)
	require.NoError(t, err)
	assert.NotEmpty(t, code)
	assert.WithinDuration(t, time.Now().Add(7*24*time.Hour), expires, time.Minute)

	invites, err := f.admin.Invites(ctx)
	require.NoError(t, err)
	require.Len(t, invites, 1)
	assert.Equal(t, int32(1), invites[0].Role)

	_, _, _, err = f.admin.CreateInvite(ctx, 7)
	require.Error(t, err, "no such role")

	require.NoError(t, f.admin.RevokeInvite(ctx, id))
	assert.ErrorIs(t, f.admin.RevokeInvite(ctx, id), ErrInvalidInvite)
}

// Deleting ends the logins and removes the account; the last ADMIN stays.
func TestAdmin_DeleteUser(t *testing.T) {
	t.Parallel()
	f := newAdmin(t)
	ctx := context.Background()
	owner := f.user(t, "owner@example.com", 1)
	bob := f.user(t, "bob@example.com", 0)
	f.login(t, bob.ID, "s-bob")

	require.NoError(t, f.admin.DeleteUser(ctx, bob.ID))
	assert.Equal(t, 0, live(t, f, bob.ID))
	_, err := f.users.UserByID(ctx, bob.ID)
	require.Error(t, err)
	require.ErrorIs(t, f.admin.DeleteUser(ctx, bob.ID), ErrUserNotFound)

	require.ErrorIs(t, f.admin.DeleteUser(ctx, owner.ID), ErrLastAdmin)
	second := f.user(t, "second@example.com", 1)
	require.NoError(t, f.admin.SetBlocked(ctx, second.ID, true))
	require.ErrorIs(t, f.admin.DeleteUser(ctx, owner.ID), ErrLastAdmin, "a blocked ADMIN cannot log in")
	require.NoError(t, f.admin.DeleteUser(ctx, second.ID), "the owner stays")

	third := f.user(t, "third@example.com", 1)
	require.NoError(t, f.admin.SetBlocked(ctx, owner.ID, true), "the panel blocks first")
	require.NoError(t, f.admin.DeleteUser(ctx, owner.ID), "another ADMIN remains")

	_ = third
}

func migrationNumber(path string) int {
	n, _ := strconv.Atoi(strings.SplitN(filepath.Base(path), "_", 2)[0])
	return n
}
