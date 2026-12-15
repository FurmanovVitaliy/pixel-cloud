package postgres_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/postgres"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
)

// calls is every call of the storage, each answering only its error.
func calls(s *postgres.Storage) map[string]func(ctx context.Context) error {
	name, blocked := "x", true

	return map[string]func(ctx context.Context) error{
		"Register":    func(ctx context.Context) error { return s.Register(ctx, "a@example.com", "alice", "h", "", "local") },
		"UserByEmail": func(ctx context.Context) error { _, err := s.UserByEmail(ctx, "a@example.com"); return err },
		"UserByID":    func(ctx context.Context) error { _, err := s.UserByID(ctx, 1); return err },
		"Update":      func(ctx context.Context) error { return s.Update(ctx, 1, nil, &name, nil, nil, &blocked) },
		"Delete":      func(ctx context.Context) error { return s.Delete(ctx, 1) },
		"App":         func(ctx context.Context) error { _, err := s.App(ctx, 1); return err },
		"CreateInvite": func(ctx context.Context) error {
			_, err := s.CreateInvite(ctx, []byte("h"), 0, 0, time.Now().Add(time.Hour))
			return err
		},
		"RevokeInvite":         func(ctx context.Context) error { return s.RevokeInvite(ctx, 1) },
		"DeleteExpiredInvites": func(ctx context.Context) error { _, err := s.DeleteExpiredInvites(ctx); return err },
		"Invites":              func(ctx context.Context) error { _, err := s.Invites(ctx); return err },
		"RegisterWithInvite": func(ctx context.Context) error {
			return s.RegisterWithInvite(ctx, []byte("h"), "a@example.com", "alice", "h")
		},
		"SetRole":    func(ctx context.Context) error { return s.SetRole(ctx, "a@example.com", 1) },
		"Users":      func(ctx context.Context) error { _, err := s.Users(ctx); return err },
		"UsersAfter": func(ctx context.Context) error { _, err := s.UsersAfter(ctx, 0, 10); return err },
		"SetSteamID": func(ctx context.Context) error { return s.SetSteamID(ctx, 1, 76561198000000001) },
		"AddEmailToken": func(ctx context.Context) error {
			return s.AddEmailToken(ctx, 1, mailing.TokenVerify, []byte("h"), time.Now())
		},
		"AddEmailTokenWithinLimit": func(ctx context.Context) error {
			_, err := s.AddEmailTokenWithinLimit(ctx, 1, mailing.TokenReset, []byte("h"), time.Now(), time.Now().Add(-time.Hour), 3)
			return err
		},
		"LastEmailToken": func(ctx context.Context) error {
			_, err := s.LastEmailToken(ctx, 1, mailing.TokenVerify)
			return err
		},
		"CountEmailTokensSince": func(ctx context.Context) error {
			_, err := s.CountEmailTokensSince(ctx, 1, mailing.TokenVerify, time.Now())
			return err
		},
		"TakeEmailTokenAttempt": func(ctx context.Context) error {
			_, err := s.TakeEmailTokenAttempt(ctx, 1, mailing.TokenVerify, 5)
			return err
		},
		"DeleteEmailTokens": func(ctx context.Context) error { return s.DeleteEmailTokens(ctx, 1, mailing.TokenVerify) },
		"SetEmailVerified":  func(ctx context.Context) error { return s.SetEmailVerified(ctx, 1) },
	}
}

// A database without the tables, and one that is gone, fail every call as the storage's internal
// error: nothing of Postgres reaches the client.
func TestStorage_DatabaseFailures(t *testing.T) {
	t.Parallel()

	s, pool := newStorage(t)
	ctx := context.Background()

	_, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;")
	require.NoError(t, err)

	for name, call := range calls(s) {
		require.ErrorIs(t, call(ctx), account.ErrInternal, "no tables: %s", name)
	}

	pool.Close()

	for name, call := range calls(s) {
		require.ErrorIs(t, call(ctx), account.ErrInternal, "no database: %s", name)
	}

	_, err = postgres.SealPlainEmails(ctx, pool, testEmails(t))
	require.Error(t, err, "no database")
}

// failOn makes Postgres refuse the event on the table, at the statement or, deferred, at the
// commit.
func failOn(t *testing.T, pool *pgxpool.Pool, table, event string, deferred bool) {
	t.Helper()

	ctx := context.Background()
	_, err := pool.Exec(ctx, `CREATE OR REPLACE FUNCTION refuse() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$ LANGUAGE plpgsql`)
	require.NoError(t, err)

	when := ""
	if deferred {
		when = "CONSTRAINT"
	}

	q := `CREATE ` + when + ` TRIGGER refuse_` + event + ` AFTER ` + event + ` ON ` + table
	if deferred {
		q += ` DEFERRABLE INITIALLY DEFERRED`
	}

	_, err = pool.Exec(ctx, q+` FOR EACH ROW EXECUTE FUNCTION refuse()`)
	require.NoError(t, err)
}

// An invite registers no one when a step of its transaction fails, and stays.
func TestRegisterWithInvite_StepsThatFail(t *testing.T) {
	t.Parallel()

	for name, step := range map[string]struct {
		table, event string
		deferred     bool
	}{
		"the account":       {"users", "INSERT", false},
		"spending the code": {"invites", "DELETE", false},
		"the commit":        {"users", "INSERT", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s, pool := newStorage(t)
			ctx := context.Background()

			_, err := s.CreateInvite(ctx, []byte("code"), 0, 0, time.Now().Add(time.Hour))
			require.NoError(t, err)
			failOn(t, pool, step.table, step.event, step.deferred)

			require.ErrorIs(t, s.RegisterWithInvite(ctx, []byte("code"), "a@example.com", "alice", "h"), account.ErrInternal)

			list, err := s.Invites(ctx)
			require.NoError(t, err)
			assert.Len(t, list, 1, "the invite stays")
		})
	}
}

// A taken name with an invite is told apart from a taken email.
func TestRegisterWithInvite_TakenName(t *testing.T) {
	t.Parallel()

	s, _ := newStorage(t)
	ctx := context.Background()

	require.NoError(t, s.Register(ctx, "a@example.com", "alice", "h", "", "local"))
	_, err := s.CreateInvite(ctx, []byte("code"), 0, 0, time.Now().Add(time.Hour))
	require.NoError(t, err)

	require.ErrorIs(t, s.RegisterWithInvite(ctx, []byte("code"), "b@example.com", "alice", "h"), account.ErrUsenameAlreadyExists)
}

// Update changes only what it is given; a taken email or name is refused as such.
func TestUpdate(t *testing.T) {
	t.Parallel()

	s, _ := newStorage(t)
	ctx := context.Background()

	require.NoError(t, s.Register(ctx, "a@example.com", "alice", "h", "", "local"))
	require.NoError(t, s.Register(ctx, "b@example.com", "bob", "h", "", "local"))
	alice, err := s.UserByEmail(ctx, "a@example.com")
	require.NoError(t, err)

	email, name, hash, avatar, blocked := "alice2@example.com", "alice2", "new-hash", "https://a.example/a.png", true
	require.NoError(t, s.Update(ctx, alice.ID, &email, &name, &hash, &avatar, &blocked))
	require.NoError(t, s.Update(ctx, alice.ID, nil, nil, nil, nil, nil), "nothing to change")

	got, err := s.UserByID(ctx, alice.ID)
	require.NoError(t, err)
	assert.Equal(t, "alice2@example.com", got.Email)
	assert.Equal(t, "alice2", got.Username)
	assert.Equal(t, []byte("new-hash"), got.PassHash)
	assert.True(t, got.PasswordDerived)
	assert.Equal(t, avatar, got.Avatar)
	assert.True(t, got.IsBlocked)

	taken := "b@example.com"
	require.ErrorIs(t, s.Update(ctx, alice.ID, &taken, nil, nil, nil, nil), account.ErrEmailAlreadyExists)

	takenName := "bob"
	require.ErrorIs(t, s.Update(ctx, alice.ID, nil, &takenName, nil, nil, nil), account.ErrUsenameAlreadyExists)

	require.NoError(t, s.Delete(ctx, alice.ID))
	_, err = s.UserByID(ctx, alice.ID)
	require.ErrorIs(t, err, account.ErrUserNotFound)
}

// An invite remembers who made it.
func TestCreateInvite_ByAnAdmin(t *testing.T) {
	t.Parallel()

	s, pool := newStorage(t)
	ctx := context.Background()

	require.NoError(t, s.Register(ctx, "a@example.com", "alice", "h", "", "local"))
	alice, err := s.UserByEmail(ctx, "a@example.com")
	require.NoError(t, err)

	id, err := s.CreateInvite(ctx, []byte("code"), 0, alice.ID, time.Now().Add(time.Hour))
	require.NoError(t, err)

	var by int64
	require.NoError(t, pool.QueryRow(ctx, `SELECT created_by FROM invites WHERE id = $1`, id).Scan(&by))
	assert.Equal(t, alice.ID, by)
}

// A code for a user who is not there is refused by the database, and so is the confirmation of
// one.
func TestEmailTokens_UnknownUser(t *testing.T) {
	t.Parallel()

	s, _ := newStorage(t)
	ctx := context.Background()

	require.ErrorIs(t, s.AddEmailToken(ctx, 4242, mailing.TokenVerify, []byte("h"), time.Now()), account.ErrInternal)
	require.ErrorIs(t, s.SetEmailVerified(ctx, 4242), account.ErrUserNotFound)
	require.NoError(t, s.DeleteEmailTokens(ctx, 4242, mailing.TokenVerify))
}

// The keys are 32 bytes each; a damaged sealed email, or one of another row, does not open.
func TestEmailCodec(t *testing.T) {
	t.Parallel()

	_, err := postgres.NewEmailCodec([]byte("short"), bytes.Repeat([]byte{2}, 32))
	require.Error(t, err)

	codec := testEmails(t)
	lookup, sealed, err := codec.Seal("Alice@Example.com")
	require.NoError(t, err)

	email, err := codec.Open(sealed, lookup)
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", email)

	_, err = codec.Open(sealed[:4], lookup)
	require.Error(t, err)

	_, err = codec.Open(sealed, codec.Lookup("bob@example.com"))
	require.Error(t, err)
}

// The emails stored in the clear before migration 6 are sealed and cleared.
func TestSealPlainEmails(t *testing.T) {
	t.Parallel()

	_, pool := newStorage(t)
	ctx := context.Background()
	codec := testEmails(t)

	_, err := pool.Exec(ctx, `ALTER TABLE users ADD COLUMN email TEXT`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO users (email, email_hmac, email_enc, username, pass_hash, provider) VALUES ('old@example.com', '\x00', '\x00', 'old', 'h', 'local')`)
	require.NoError(t, err)

	n, err := postgres.SealPlainEmails(ctx, pool, codec)
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	var plain *string

	var sealed, lookup []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT email, email_enc, email_hmac FROM users`).Scan(&plain, &sealed, &lookup))
	assert.Nil(t, plain)

	email, err := codec.Open(sealed, lookup)
	require.NoError(t, err)
	assert.Equal(t, "old@example.com", email)

	failOn(t, pool, "users", "UPDATE", false)
	_, err = pool.Exec(ctx, `UPDATE users SET email = 'again@example.com'`)
	require.Error(t, err, "the trigger refuses")

	_, err = pool.Exec(ctx, `DROP TRIGGER refuse_UPDATE ON users`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE users SET email = 'again@example.com'`)
	require.NoError(t, err)
	failOn(t, pool, "users", "UPDATE", false)

	_, err = postgres.SealPlainEmails(ctx, pool, codec)
	require.Error(t, err, "an email that is not sealed")

	_, err = pool.Exec(ctx, `ALTER TABLE users DROP COLUMN email`)
	require.NoError(t, err)
	_, err = postgres.SealPlainEmails(ctx, pool, codec)
	require.Error(t, err, "no column of plain emails")
}
