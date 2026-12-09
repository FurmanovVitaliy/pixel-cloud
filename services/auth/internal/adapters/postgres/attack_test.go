package postgres_test

import (
	"context"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What reaches the database as data stays data: SQL in a name, an email or an avatar is stored and
// read back as written, matches nothing it was not, and drops no table. The boundary turns most of
// it away first (sso.proto); the storage holds even when it does not.
func TestStorage_SQLInValuesIsData(t *testing.T) {
	t.Parallel()

	s, pool := newStorage(t)
	ctx := context.Background()

	registerUser(t, s) // alice@example.com

	email := `mallory@example.com' OR '1'='1`
	name := `x'); DROP TABLE users; --`
	require.NoError(t, s.Register(ctx, email, name, "hash", "", "local"))

	mallory, err := s.UserByEmail(ctx, email)
	require.NoError(t, err)
	assert.Equal(t, name, mallory.Username)

	avatar := `https://a.example/x.png"><script>alert(1)</script>'; DELETE FROM users; --`
	require.NoError(t, s.Update(ctx, mallory.ID, nil, nil, nil, &avatar, nil))

	again, err := s.UserByID(ctx, mallory.ID)
	require.NoError(t, err)
	assert.Equal(t, avatar, again.Avatar)

	for _, probe := range []string{`' OR 1=1 --`, `alice@example.com' --`, `%`, `*`} {
		_, probeErr := s.UserByEmail(ctx, probe)
		require.ErrorIs(t, probeErr, account.ErrUserNotFound, probe)
	}

	var users int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users))
	assert.Equal(t, 2, users, "both accounts, no table dropped, no row deleted")

	alice, err := s.UserByEmail(ctx, "alice@example.com")
	require.NoError(t, err)
	assert.Equal(t, "alice", alice.Username, "the other account is untouched")
}

// Garbage the boundary would refuse is refused by the database too, and writes nothing half way.
func TestStorage_GarbageIsRefusedWhole(t *testing.T) {
	t.Parallel()

	s, pool := newStorage(t)
	ctx := context.Background()

	for name, user := range map[string]string{
		"a NUL byte":      "nul\x00name",
		"a name too long": strings.Repeat("n", 300),
		"broken UTF-8":    "bad\xff\xfe",
	} {
		err := s.Register(ctx, name+"@example.com", user, "hash", "", "local")
		require.Error(t, err, name)
	}

	var users int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users))
	assert.Zero(t, users)
}
