//nolint:staticcheck // ST1003: MixedCaps package name; rename deferred to a cross-module pass
package postgreClient

import (
	"bytes"
	"context"
	"log/slog"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDSN_EscapesPassword(t *testing.T) {
	t.Parallel()

	dsn := DSN(&Config{Host: "db.local", Port: "5433", Username: "sso", Password: "p@ss:w/rd#1?", Database: "sso"})

	cfg, err := pgx.ParseConfig(dsn)

	require.NoError(t, err)
	assert.Equal(t, "p@ss:w/rd#1?", cfg.Password)
	assert.Equal(t, "sso", cfg.User)
	assert.Equal(t, "db.local", cfg.Host)
	assert.Equal(t, uint16(5433), cfg.Port)
	assert.Equal(t, "sso", cfg.Database)
}

func TestDSN_UsesSSLMode(t *testing.T) {
	t.Parallel()

	for sslMode, want := range map[string]string{"": "disable", "require": "require"} {
		u, err := url.Parse(DSN(&Config{Host: "h", Port: "5432", Username: "u", Password: "p", Database: "d", SSLMode: sslMode}))
		require.NoError(t, err)
		assert.Equal(t, want, u.Query().Get("sslmode"), "ssl mode %q", sslMode)
	}
}

// A failed connection names the database, never its password.
func TestNew_DoesNotLogThePassword(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	_, err := NewWithLogger(context.Background(), &Config{
		Host: "127.0.0.1", Port: "1", Username: "sso", Password: "s3cret-pass", Database: "sso",
		MaxConns: 1, MaxAttempts: 2, RetryDelay: time.Millisecond, ConnTimeout: time.Second, QueryTimeout: time.Second,
	}, slog.New(slog.NewJSONHandler(&out, nil)))
	require.Error(t, err)
	assert.Contains(t, out.String(), "127.0.0.1", "the log still says where it connects")
	assert.NotContains(t, out.String(), "s3cret-pass")
	assert.NotContains(t, err.Error(), "s3cret-pass")
}
