package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	postgreClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/postgre"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/postgres"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// database: the tests share one database and recreate its schema, so one holds it at a time.
var database sync.Mutex

// newStorage connects to the database from AUTH_TEST_POSTGRES_DSN and recreates the schema
// from the service migrations. Without the variable the test is skipped.
func newStorage(t *testing.T) (*postgres.Storage, *pgxpool.Pool) {
	t.Helper()

	dsn := os.Getenv("AUTH_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("AUTH_TEST_POSTGRES_DSN is not set")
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
	require.NotEmpty(t, files)
	// By number, not as strings: 10_ comes after 9_, not after 1_.
	sort.Slice(files, func(i, j int) bool { return migrationNumber(files[i]) < migrationNumber(files[j]) })

	for _, f := range files {
		sql, err := os.ReadFile(f)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, string(sql))
		require.NoError(t, err, f)
	}

	return postgres.New(pool, testEmails(t)), pool
}

func migrationNumber(path string) int {
	n, _ := strconv.Atoi(strings.SplitN(filepath.Base(path), "_", 2)[0])
	return n
}

func testEmails(t *testing.T) *postgres.EmailCodec {
	t.Helper()

	codec, err := postgres.NewEmailCodec(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	require.NoError(t, err)

	return codec
}

func registerUser(t *testing.T, s *postgres.Storage) {
	t.Helper()
	require.NoError(t, s.Register(context.Background(), "alice@example.com", "alice", "hash", "", "local"))
}

func TestUserByID_UnknownIsNotFound(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	_, err := s.UserByID(context.Background(), 4242)

	assert.ErrorIs(t, err, account.ErrUserNotFound, "got %v", err)
}

func TestUserByEmail_UnknownIsNotFound(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	_, err := s.UserByEmail(context.Background(), "nobody@example.com")

	assert.ErrorIs(t, err, account.ErrUserNotFound, "got %v", err)
}

func TestApp_UnknownIsNotFound(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	_, err := s.App(context.Background(), 4242)

	assert.ErrorIs(t, err, account.ErrAppNotFound, "got %v", err)
}

// The signing secret of access tokens lives only in the config: a dump of the database must
// not be enough to mint a token.
func TestApp_HoldsNoSigningSecret(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	app, err := s.App(context.Background(), 1)

	require.NoError(t, err)
	assert.Empty(t, app.Secret, "the secret comes from the config, not from the database")
}

// An invite creates one account, with the role of the invite.
func TestRegisterWithInvite_UsesTheInviteOnce(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	ctx := context.Background()
	hash := []byte("hash-of-the-code")
	_, err := s.CreateInvite(ctx, hash, 1, 0, time.Now().Add(time.Hour))
	require.NoError(t, err)

	require.NoError(t, s.RegisterWithInvite(ctx, hash, "alice@example.com", "alice", "pass"))
	err = s.RegisterWithInvite(ctx, hash, "bob@example.com", "bob", "pass")
	require.ErrorIs(t, err, account.ErrInviteInvalid)

	alice, err := s.UserByEmail(ctx, "alice@example.com")
	require.NoError(t, err)
	assert.Equal(t, int32(1), alice.Role)

	_, err = s.UserByEmail(ctx, "bob@example.com")
	require.ErrorIs(t, err, account.ErrUserNotFound)

	// The used invite is gone: nothing records who invited whom.
	invites, err := s.Invites(ctx)
	require.NoError(t, err)
	assert.Empty(t, invites)
}

func TestRegisterWithInvite_RejectsUnknownAndExpired(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	ctx := context.Background()
	_, err := s.CreateInvite(ctx, []byte("expired"), 0, 0, time.Now().Add(-time.Minute))
	require.NoError(t, err)

	require.ErrorIs(t, s.RegisterWithInvite(ctx, []byte("unknown"), "a@example.com", "a", "p"), account.ErrInviteInvalid)
	assert.ErrorIs(t, s.RegisterWithInvite(ctx, []byte("expired"), "a@example.com", "a", "p"), account.ErrInviteInvalid)
}

// A taken email leaves the invite unused.
func TestRegisterWithInvite_KeepsTheInviteWhenTheEmailIsTaken(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	ctx := context.Background()

	registerUser(t, s)
	_, err := s.CreateInvite(ctx, []byte("code"), 0, 0, time.Now().Add(time.Hour))
	require.NoError(t, err)

	require.ErrorIs(t, s.RegisterWithInvite(ctx, []byte("code"), "alice@example.com", "other", "p"), account.ErrEmailAlreadyExists)
	require.NoError(t, s.RegisterWithInvite(ctx, []byte("code"), "carol@example.com", "carol", "p"))
}

func TestSetRole(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	ctx := context.Background()

	registerUser(t, s)

	require.NoError(t, s.SetRole(ctx, "alice@example.com", 1))
	alice, err := s.UserByEmail(ctx, "alice@example.com")
	require.NoError(t, err)
	assert.Equal(t, int32(1), alice.Role)
	assert.ErrorIs(t, s.SetRole(ctx, "nobody@example.com", 1), account.ErrUserNotFound)
}

// The list has the open invites only: an expired one waits for its removal unseen.
func TestInvites_OnlyOpen(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	ctx := context.Background()
	open, err := s.CreateInvite(ctx, []byte("open"), 0, 0, time.Now().Add(time.Hour))
	require.NoError(t, err)
	_, err = s.CreateInvite(ctx, []byte("expired"), 1, 0, time.Now().Add(-time.Minute))
	require.NoError(t, err)

	invites, err := s.Invites(ctx)
	require.NoError(t, err)
	require.Len(t, invites, 1)
	assert.Equal(t, open, invites[0].ID)
}

// Expired invites go; valid ones stay.
func TestDeleteExpiredInvites(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	ctx := context.Background()
	_, err := s.CreateInvite(ctx, []byte("valid"), 0, 0, time.Now().Add(time.Hour))
	require.NoError(t, err)
	_, err = s.CreateInvite(ctx, []byte("expired"), 0, 0, time.Now().Add(-time.Minute))
	require.NoError(t, err)

	n, err := s.DeleteExpiredInvites(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)

	invites, err := s.Invites(ctx)
	require.NoError(t, err)
	assert.Len(t, invites, 1)
}

func TestRevokeInvite_OnlyUnused(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	ctx := context.Background()
	open, err := s.CreateInvite(ctx, []byte("open"), 0, 0, time.Now().Add(time.Hour))
	require.NoError(t, err)
	used, err := s.CreateInvite(ctx, []byte("used"), 0, 0, time.Now().Add(time.Hour))
	require.NoError(t, err)
	require.NoError(t, s.RegisterWithInvite(ctx, []byte("used"), "alice@example.com", "alice", "p"))

	require.NoError(t, s.RevokeInvite(ctx, open))
	require.ErrorIs(t, s.RegisterWithInvite(ctx, []byte("open"), "bob@example.com", "bob", "p"), account.ErrInviteInvalid)
	require.ErrorIs(t, s.RevokeInvite(ctx, used), account.ErrInviteInvalid)
	assert.ErrorIs(t, s.RevokeInvite(ctx, open), account.ErrInviteInvalid)
}

// A phone may capitalise the first letter of an email; the account is still found.
func TestUserByEmail_IgnoresCase(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	registerUser(t, s)

	user, err := s.UserByEmail(context.Background(), "Alice@Example.com")

	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", user.Email)
}

// Two accounts may not differ only in the case of their email.
func TestRegister_EmailUniqueRegardlessOfCase(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	registerUser(t, s)

	err := s.Register(context.Background(), "ALICE@example.com", "alice2", "hash", "", "local")

	assert.ErrorIs(t, err, account.ErrEmailAlreadyExists)
}

// The database keeps no email in the clear: a dump finds neither the address nor its domain,
// while the user is still found by it.
func TestEmails_AreSealedInTheDatabase(t *testing.T) {
	t.Parallel()
	s, pool := newStorage(t)
	registerUser(t, s)

	ctx := context.Background()

	var dump string
	require.NoError(t, pool.QueryRow(ctx, `SELECT string_agg(t::text, '') FROM users t`).Scan(&dump))
	assert.NotContains(t, dump, "alice@example.com")
	assert.NotContains(t, dump, "example.com")

	user, err := s.UserByEmail(ctx, "Alice@Example.com")
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", user.Email)

	// Another HMAC key finds no one: the lookup is not a plain hash anyone can recompute.
	other, err := postgres.NewEmailCodec(bytes.Repeat([]byte{9}, 32), bytes.Repeat([]byte{2}, 32))
	require.NoError(t, err)
	_, err = postgres.New(pool, other).UserByEmail(ctx, "alice@example.com")
	assert.ErrorIs(t, err, account.ErrUserNotFound)
}

// The owner's panel lists every user, by id, with the email opened.
func TestUsers(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)

	ctx := context.Background()
	for _, email := range []string{"bob@example.com", "alice@example.com"} {
		require.NoError(t, s.Register(ctx, email, email[:3], "hash", "", "local"))
	}

	users, err := s.Users(ctx)
	require.NoError(t, err)
	require.Len(t, users, 2)
	assert.Equal(t, "bob@example.com", users[0].Email)
	assert.Equal(t, "alice@example.com", users[1].Email)
	assert.Less(t, users[0].ID, users[1].ID)
}

// A user whose email does not open, as after a change of enc_key, is listed without it and
// does not hide the others; found by id, they come with the error.
func TestUsers_EmailThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	s, pool := newStorage(t)

	ctx := context.Background()
	for _, email := range []string{"bob@example.com", "alice@example.com"} {
		require.NoError(t, s.Register(ctx, email, email[:3], "hash", "", "local"))
	}

	_, err := pool.Exec(ctx, `UPDATE users SET email_enc = 'damaged' WHERE username = 'bob'`)
	require.NoError(t, err)

	users, err := s.Users(ctx)
	require.NoError(t, err)
	require.Len(t, users, 2)
	assert.Equal(t, "bob", users[0].Username)
	assert.Empty(t, users[0].Email)
	assert.Equal(t, "alice@example.com", users[1].Email)

	bob, err := s.UserByID(ctx, users[0].ID)
	require.ErrorIs(t, err, account.ErrEmailUnreadable)
	assert.Equal(t, "bob", bob.Username)
}

// A linked Steam account comes back with the user, is one user's only, and goes when unlinked;
// the database holds it sealed, not in the clear.
func TestSetSteamID(t *testing.T) {
	t.Parallel()
	s, pool := newStorage(t)
	ctx := context.Background()

	registerUser(t, s)
	require.NoError(t, s.Register(ctx, "bob@example.com", "bob", "hash", "", "local"))
	alice, err := s.UserByEmail(ctx, "alice@example.com")
	require.NoError(t, err)
	bob, err := s.UserByEmail(ctx, "bob@example.com")
	require.NoError(t, err)

	require.NoError(t, s.SetSteamID(ctx, alice.ID, 76561197960287930))
	got, err := s.UserByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, uint64(76561197960287930), got.SteamID)

	var plain int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE position('76561197960287930' in encode(steam_id_enc, 'escape')) > 0`).Scan(&plain))
	assert.Zero(t, plain)

	require.ErrorIs(t, s.SetSteamID(ctx, bob.ID, 76561197960287930), account.ErrSteamAlreadyLinked)
	require.ErrorIs(t, s.SetSteamID(ctx, 999, 1), account.ErrUserNotFound)

	require.NoError(t, s.SetSteamID(ctx, alice.ID, 0))
	got, err = s.UserByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Zero(t, got.SteamID)
	require.NoError(t, s.SetSteamID(ctx, bob.ID, 76561197960287930), "an unlinked account can be linked by another")
}

// The codes and links sent: the newest of a kind works, the rows count the sends, an
// expired or replaced reset link finds no one.
func TestEmailTokens(t *testing.T) {
	t.Parallel()
	s, _ := newStorage(t)
	ctx := context.Background()

	registerUser(t, s)

	user, err := s.UserByEmail(ctx, "alice@example.com")
	require.NoError(t, err)
	assert.False(t, user.EmailVerified, "a new account has its email unconfirmed")
	require.NoError(t, s.SetEmailVerified(ctx, user.ID))
	user, err = s.UserByID(ctx, user.ID)
	require.NoError(t, err)
	assert.True(t, user.EmailVerified)

	later := time.Now().Add(15 * time.Minute)
	require.NoError(t, s.AddEmailToken(ctx, user.ID, mailing.TokenVerify, []byte("first"), later))
	require.NoError(t, s.AddEmailToken(ctx, user.ID, mailing.TokenVerify, []byte("second"), later))

	last, err := s.LastEmailToken(ctx, user.ID, mailing.TokenVerify)
	require.NoError(t, err)
	assert.Equal(t, []byte("second"), last.Hash)

	sent, err := s.CountEmailTokensSince(ctx, user.ID, mailing.TokenVerify, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	assert.Equal(t, 2, sent)

	// A try is taken before the code is compared, in one statement: parallel tries cannot pass
	// the limit.
	for range 5 {
		taken, takeErr := s.TakeEmailTokenAttempt(ctx, user.ID, mailing.TokenVerify, 5)
		require.NoError(t, takeErr)
		assert.Equal(t, []byte("second"), taken.Hash)
	}

	_, err = s.TakeEmailTokenAttempt(ctx, user.ID, mailing.TokenVerify, 5)
	require.ErrorIs(t, err, account.ErrTokenNotFound, "the sixth try finds no code")

	_, err = s.LastEmailToken(ctx, 4242, mailing.TokenVerify)
	require.ErrorIs(t, err, account.ErrTokenNotFound)

	since := time.Now().Add(-time.Hour)
	added, err := s.AddEmailTokenWithinLimit(ctx, user.ID, mailing.TokenReset, []byte("r1"), later, since, 1)
	require.NoError(t, err)
	assert.True(t, added)

	added, err = s.AddEmailTokenWithinLimit(ctx, user.ID, mailing.TokenReset, []byte("r2"), later, since, 1)
	require.NoError(t, err)
	assert.False(t, added)
}

// UserByEmail is a read: it does not write the row and does not stamp last_login.
func TestUserByEmail_DoesNotWriteTheRow(t *testing.T) {
	t.Parallel()

	codec := testEmails(t)
	lookup, sealed, err := codec.Seal("alice@example.com")
	require.NoError(t, err)

	var queries []string

	note := func(sql string) { queries = append(queries, sql) }
	client := &postgreClient.MockClient{
		MockQueryRow: func(_ context.Context, sql string, _ ...any) pgx.Row {
			note(sql)

			return userRow{lookup: lookup, sealed: sealed}
		},
		MockExec: func(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
			note(sql)

			return pgconn.CommandTag{}, nil
		},
		MockQuery: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			note(sql)

			return nil, errors.New("UserByEmail must not query a set")
		},
		MockBegin: func(context.Context) (pgx.Tx, error) {
			return nil, errors.New("UserByEmail must not start a transaction")
		},
	}

	user, err := postgres.New(client, codec).UserByEmail(context.Background(), "alice@example.com")

	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", user.Email)
	require.NotEmpty(t, queries)

	for _, sql := range queries {
		folded := strings.ToLower(sql)
		assert.NotContains(t, folded, "update", sql)
		assert.NotContains(t, folded, "insert", sql)
		assert.NotContains(t, folded, "last_login", sql)
	}
}

// userRow is the one row UserByEmail scans.
type userRow struct {
	lookup []byte
	sealed []byte
}

func (r userRow) Scan(dest ...any) error {
	if len(dest) != 13 {
		return errors.New("UserByEmail scans an unexpected number of columns")
	}

	*dest[0].(*int64) = 7
	*dest[1].(*[]byte) = r.lookup
	*dest[2].(*[]byte) = r.sealed
	*dest[3].(*string) = "alice"
	*dest[4].(*[]byte) = []byte("hash")
	*dest[5].(*string) = account.ProviderLocal
	*dest[6].(*string) = ""
	*dest[7].(*int32) = 0
	*dest[8].(*bool) = false
	*dest[9].(*[]byte) = nil
	*dest[10].(*[]byte) = nil
	*dest[11].(*bool) = true
	*dest[12].(*bool) = true

	return nil
}
