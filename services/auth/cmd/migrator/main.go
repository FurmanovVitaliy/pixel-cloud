package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"

	postgreClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/postgre"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/postgres"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/config"
	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres" // PgSQL driver
	_ "github.com/golang-migrate/migrate/v4/source/file"       // file source driver
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	var migrationsPath, migrationsTable string

	// The flag used to be ignored, so existing databases keep their migrations in the
	// golang-migrate default table; the default keeps it.
	flag.StringVar(&migrationsTable, "migrations-table", "schema_migrations", "name of the migrations table")
	flag.StringVar(&migrationsPath, "migrations-path", "./migrations", "path to migrations")

	configPath := flag.String("config", os.Getenv("CONFIG_PATH"), "path to auth's config file (or CONFIG_PATH)")

	flag.Parse()

	// auth's own configuration: the migrator reaches the same database.
	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("bad configuration", "error", err)
		os.Exit(2)
	}

	if migrationsPath == "" {
		slog.Error("migrations path is required. Use -migrations-path flag to specify the path to migrations directory")
		os.Exit(1)
	}

	// Check if migrations directory exists
	if _, statErr := os.Stat(migrationsPath); os.IsNotExist(statErr) {
		slog.Error("migrations directory does not exist", "path", migrationsPath)
		slog.Info("Use -migrations-path flag to specify the path to migrations directory")
		os.Exit(1)
	}

	slog.Info("Loaded configuration for database",
		"username", cfg.Postgres.Username,
		"host", cfg.Postgres.Host,
		"port", cfg.Postgres.Port,
		"database", cfg.Postgres.Database)

	// The migrations run as the administrator when there is one; the service's role then gets only
	// the rows of its tables (ensureServiceRole).
	adminUser, adminPassword, asAdmin, err := adminCredentials()
	if err != nil {
		slog.Error("failed to read the administrator", "error", err)
		os.Exit(1)
	}

	connect := *(*postgreClient.Config)(&cfg.Postgres)
	if asAdmin {
		connect.Username, connect.Password = adminUser, adminPassword
	}

	dsn := postgreClient.DSN(&connect)

	dbURL, err := url.Parse(dsn)
	if err != nil {
		slog.Error("failed to build the database URL", "error", err)
		os.Exit(1)
	}

	query := dbURL.Query()
	query.Set("x-migrations-table", migrationsTable)
	dbURL.RawQuery = query.Encode()

	m, err := migrate.New(
		"file://"+migrationsPath,
		dbURL.String(),
	)
	if err != nil {
		slog.Error("failed to create migrator", "error", err)
		os.Exit(1)
	}

	hmacKey, encKey, err := cfg.EmailKeys()
	if err != nil {
		slog.Error("failed to read the email keys", "error", err)
		os.Exit(1)
	}

	codec, err := postgres.NewEmailCodec(hmacKey, encKey)
	if err != nil {
		slog.Error("failed to read the email keys", "error", err)
		os.Exit(1)
	}

	if err := migrateSealingEmails(context.Background(), m, dsn, codec); err != nil {
		slog.Error("failed to apply migrations", "error", err)
		os.Exit(1)
	}

	if asAdmin {
		if err := serviceRole(context.Background(), dsn, cfg, migrationsTable); err != nil {
			slog.Error("failed to set up the service's role", "error", err)
			os.Exit(1)
		}

		slog.Info("the service's role is set up", "role", cfg.Postgres.Username)
	}

	slog.Info("migrations applied successfully")
}

// sealEmailsVersion is the migration after which the emails stored in the clear are sealed,
// before the next one drops them.
const sealEmailsVersion = 6

// migrateSealingEmails applies the migrations and, at sealEmailsVersion, seals the emails a
// database keeps in the clear. Run again after a failure, it goes on where it stopped.
func migrateSealingEmails(ctx context.Context, m *migrate.Migrate, dsn string, codec *postgres.EmailCodec) error {
	version, dirty, err := m.Version()
	if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
		return err
	}

	if dirty {
		return fmt.Errorf("the database is dirty at migration %d: fix it by hand first", version)
	}

	if errors.Is(err, migrate.ErrNilVersion) || version < sealEmailsVersion {
		if err := m.Migrate(sealEmailsVersion); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return err
		}

		version = sealEmailsVersion
	}

	if version == sealEmailsVersion {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			return err
		}

		sealed, err := postgres.SealPlainEmails(ctx, pool, codec)
		pool.Close()

		if err != nil {
			return err
		}

		slog.InfoContext(ctx, "emails sealed", "count", sealed)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}

	return nil
}

// serviceRole sets up the role auth connects as, from the administrator's connection.
func serviceRole(ctx context.Context, adminDSN string, cfg *config.Config, migrationsTable string) error {
	pool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		return err
	}
	defer pool.Close()

	return ensureServiceRole(ctx, pool, cfg.Postgres.Username, cfg.Postgres.Password, cfg.Postgres.Database, migrationsTable)
}
