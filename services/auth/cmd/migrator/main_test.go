package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/postgres"
	"github.com/golang-migrate/migrate/v4"
	"github.com/jackc/pgx/v5/pgxpool"
)

// testAdminDSN returns the DSN of the admin database used to create throwaway test
// databases. It defaults to the project's test PostgreSQL container.
func testAdminDSN() string {
	if dsn := os.Getenv("MIGRATOR_TEST_DSN"); dsn != "" {
		return dsn
	}

	return "postgres://postgres:test@127.0.0.1:55432/postgres?sslmode=disable"
}

// createTestDatabase creates a throwaway database and returns its DSN. The test is
// skipped when the test database is not available.
func createTestDatabase(t *testing.T) string {
	t.Helper()

	adminPool, err := pgxpool.New(context.Background(), testAdminDSN())
	if err != nil {
		t.Skipf("test database not available: %v", err)
	}
	defer adminPool.Close()

	dbName := fmt.Sprintf("migr_test_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(context.Background(), fmt.Sprintf(`CREATE DATABASE %q`, dbName)); err != nil {
		t.Skipf("cannot create the test database: %v", err)
	}

	t.Cleanup(func() {
		adminPool.Exec(context.Background(), fmt.Sprintf(`DROP DATABASE %q`, dbName))
	})

	return strings.Replace(testAdminDSN(), "/postgres?", "/"+dbName+"?", 1)
}

// TestMigrations_AppsHoldNoSigningSecret applies the real migrations to a throwaway database
// and checks that apps has no column for the signing secret: it lives only in the auth config,
// so a dump of the database cannot mint access tokens.
func TestMigrations_AppsHoldNoSigningSecret(t *testing.T) {
	t.Parallel()
	dsn := createTestDatabase(t)

	m, err := migrate.New("file://../../migrations", dsn)
	if err != nil {
		t.Fatalf("migrate.New: %v", err)
	}

	if upErr := m.Up(); upErr != nil && !errors.Is(upErr, migrate.ErrNoChange) {
		t.Fatalf("m.Up: %v", upErr)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect to the test database: %v", err)
	}
	defer pool.Close()

	var columns int

	q := `SELECT count(*) FROM information_schema.columns WHERE table_name = 'apps' AND column_name = 'secret'`
	if err := pool.QueryRow(context.Background(), q).Scan(&columns); err != nil {
		t.Fatalf("read the columns of apps: %v", err)
	}

	if columns != 0 {
		t.Fatal("apps has a secret column; the signing secret must live only in the config")
	}
}

// A database with emails in the clear has them sealed on the way to the latest migration, and
// the column that held them is gone.
func TestMigrateSealingEmails_SealsTheEmailsStoredInTheClear(t *testing.T) {
	t.Parallel()
	dsn := createTestDatabase(t)

	m, err := migrate.New("file://../../migrations", dsn)
	if err != nil {
		t.Fatalf("migrate.New: %v", err)
	}

	if migrateErr := m.Migrate(5); migrateErr != nil {
		t.Fatalf("migrate to 5: %v", migrateErr)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	if _, execErr := pool.Exec(context.Background(), `INSERT INTO users (email, username, pass_hash) VALUES ('bob@example.com', 'bob', 'h')`); execErr != nil {
		t.Fatalf("insert: %v", execErr)
	}

	codec, err := postgres.NewEmailCodec(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}

	if err := migrateSealingEmails(context.Background(), m, dsn, codec); err != nil {
		t.Fatalf("migrateSealingEmails: %v", err)
	}

	var dump string
	if err := pool.QueryRow(context.Background(), `SELECT string_agg(t::text, '') FROM users t`).Scan(&dump); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(dump, "bob@example.com") {
		t.Fatalf("the email is still in the clear: %s", dump)
	}

	var lookup, sealed []byte
	if err := pool.QueryRow(context.Background(), `SELECT email_hmac, email_enc FROM users WHERE username = 'bob'`).Scan(&lookup, &sealed); err != nil {
		t.Fatal(err)
	}

	if email, err := codec.Open(sealed, lookup); err != nil || email != "bob@example.com" {
		t.Fatalf("sealed email = %q, %v", email, err)
	}
	// Run again, nothing changes and nothing fails.
	if err := migrateSealingEmails(context.Background(), m, dsn, codec); err != nil {
		t.Fatalf("second run: %v", err)
	}
}
