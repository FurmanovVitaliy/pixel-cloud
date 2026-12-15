package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The service's role reads and writes the rows of its tables and nothing more: no new table, no
// dropped one, not the migrations' table, no other database; its limits hold in each session. A
// password with a quote and a comment is a password, not SQL.
func TestEnsureServiceRole(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dsn := createTestDatabase(t)

	m, err := migrate.New("file://../../migrations", dsn)
	require.NoError(t, err)

	if upErr := m.Up(); upErr != nil && !errors.Is(upErr, migrate.ErrNoChange) {
		t.Fatalf("m.Up: %v", upErr)
	}

	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(admin.Close)

	role := fmt.Sprintf("auth_test_%d", time.Now().UnixNano())
	password := `it's'; DROP TABLE users; --`

	parsed, err := url.Parse(dsn)
	require.NoError(t, err)

	database := parsed.Path[1:]

	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), fmt.Sprintf(`DROP OWNED BY %q`, role))
		_, _ = admin.Exec(context.Background(), fmt.Sprintf(`DROP ROLE IF EXISTS %q`, role))
	})

	require.NoError(t, ensureServiceRole(ctx, admin, role, password, database, "schema_migrations"))
	// Again: a second run only grants again.
	require.NoError(t, ensureServiceRole(ctx, admin, role, password, database, "schema_migrations"))

	parsed.User = url.UserPassword(role, password)
	service, err := pgxpool.New(ctx, parsed.String())
	require.NoError(t, err)
	t.Cleanup(service.Close)

	var users int
	require.NoError(t, service.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users), "reads its rows")

	_, err = service.Exec(ctx, `DELETE FROM invites WHERE id = -1`)
	require.NoError(t, err, "writes its rows")

	for name, sql := range map[string]string{
		"a new table":             `CREATE TABLE evil (id int)`,
		"dropping a table":        `DROP TABLE users`,
		"changing a table":        `ALTER TABLE users ADD COLUMN evil int`,
		"the migrations' table":   `SELECT * FROM schema_migrations`,
		"a role of its own":       `CREATE ROLE evil`,
		"reading server files":    `SELECT pg_read_file('/etc/passwd')`,
		"running server programs": `COPY users TO PROGRAM 'id'`,
	} {
		_, execErr := service.Exec(ctx, sql)

		var pgErr *pgconn.PgError
		if assert.ErrorAs(t, execErr, &pgErr, name) {
			assert.Equal(t, "42501", pgErr.Code, "%s: insufficient privilege, got %s", name, pgErr.Message)
		}
	}

	var timeout string
	require.NoError(t, service.QueryRow(ctx, `SHOW statement_timeout`).Scan(&timeout))
	assert.Equal(t, "5s", timeout)

	_, err = service.Exec(ctx, `SELECT pg_sleep(6)`)

	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr, "a statement past the limit is canceled")
	assert.Equal(t, "57014", pgErr.Code)

	var tables int
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE tablename = 'users'`).Scan(&tables))
	assert.Equal(t, 1, tables, "the password did not run as SQL")
}
