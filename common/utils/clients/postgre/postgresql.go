//nolint:staticcheck // ST1003: MixedCaps package name; rename deferred to a cross-module pass
package postgreClient

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Client is a PostgreSQL pool client with a retrying connection.
type Client struct {
	pool    *pgxpool.Pool
	version string
	config  *Config
	log     *slog.Logger
}

// Config holds the PostgreSQL connection settings.
type Config struct {
	Host         string
	Port         string
	Username     string
	Password     string
	Database     string
	MaxConns     int32         // Max number of connections
	MinConns     int32         // Min number of connections
	MaxAttempts  int           // Max number of connection attempts
	RetryDelay   time.Duration // Delay between connection attempts
	ConnTimeout  time.Duration // Connection timeout
	QueryTimeout time.Duration // Query timeout
	SSLMode      string        // libpq sslmode; empty means "disable"
}

// DSN builds the connection URL of the config. The credentials are escaped, so a password
// may contain any character.
func DSN(config *Config) string {
	sslMode := config.SSLMode
	if sslMode == "" {
		sslMode = "disable"
	}

	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(config.Username, config.Password),
		Host:     net.JoinHostPort(config.Host, config.Port),
		Path:     "/" + config.Database,
		RawQuery: url.Values{"sslmode": {sslMode}}.Encode(),
	}

	return u.String()
}

func redacted(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return "postgres://(unparsable)"
	}

	return u.Redacted()
}

// PostgresClient is the interface the services use to talk to PostgreSQL.
//
//nolint:dupl // mirrors the MockClient struct signatures
type PostgresClient interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
	Ping(ctx context.Context) error
	Stat() *pgxpool.Stat
	Close()
}

// New creates a PostgreSQL pool and retries the connection until MaxAttempts.
func New(ctx context.Context, config *Config) (PostgresClient, error) {
	return NewWithLogger(ctx, config, nil)
}

// NewWithLogger creates a PostgreSQL pool using log (or slog.Default() when nil).
func NewWithLogger(ctx context.Context, config *Config, base *slog.Logger) (PostgresClient, error) {
	const op = "postgreClient.New"

	if base == nil {
		base = slog.Default()
	}

	log := base.With(slog.String("operation", op))

	dsn := DSN(config)
	// The log names the database without its password.
	shown := redacted(dsn)

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	poolConfig.MaxConns = config.MaxConns
	poolConfig.MinConns = config.MinConns
	poolConfig.HealthCheckPeriod = 1 * time.Minute
	poolConfig.ConnConfig.ConnectTimeout = config.ConnTimeout

	var pool *pgxpool.Pool

	var version string

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		connCtx, cancel := context.WithTimeout(ctx, config.ConnTimeout)
		pool, err = pgxpool.NewWithConfig(connCtx, poolConfig)

		cancel()

		if err == nil {
			pingCtx, cancelPing := context.WithTimeout(ctx, config.ConnTimeout)

			err = pool.Ping(pingCtx)

			cancelPing()

			if err == nil {
				queryCtx, cancelQuery := context.WithTimeout(ctx, config.QueryTimeout)

				err = pool.QueryRow(queryCtx, "SELECT version()").Scan(&version)

				cancelQuery()

				if err == nil {
					log.InfoContext(ctx, "successfully connected to PostgreSQL", slog.String("version", version))

					return &Client{
						pool:    pool,
						version: version,
						config:  config,
						log:     log,
					}, nil
				}
			}
		}

		if attempt < config.MaxAttempts {
			log.WarnContext(ctx, "connection attempt failed",
				slog.Int("attempt", attempt),
				slog.String("dsn", shown),
				slog.String("error", err.Error()))
			time.Sleep(config.RetryDelay)
		}
	}

	if pool != nil {
		pool.Close()
	}

	log.ErrorContext(ctx, "failed to connect to PostgreSQL",
		slog.String("dsn", shown),
		slog.String("error", err.Error()))

	return nil, fmt.Errorf("failed to connect after %d attempts: %w", config.MaxAttempts, err)
}

// Exec runs the SQL statement with the given arguments.
func (c *Client) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	return c.pool.Exec(ctx, sql, arguments...)
}

// Query runs the SQL query and returns the rows. The rows are read after Query returns, so the
// query's time limit lasts until they are closed.
func (c *Client) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)

	rows, err := c.pool.Query(ctx, sql, args...)
	if err != nil {
		cancel()

		return nil, err
	}

	return &timedRows{Rows: rows, cancel: cancel}, nil
}

// QueryRow runs the SQL query and returns a single row. The row is read by Scan, so the query's
// time limit lasts until it is scanned.
func (c *Client) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	ctx, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)

	return &timedRow{row: c.pool.QueryRow(ctx, sql, args...), cancel: cancel}
}

// timedRows ends the query's time limit when the rows are closed.
type timedRows struct {
	pgx.Rows
	cancel context.CancelFunc
}

func (r *timedRows) Close() {
	r.Rows.Close()
	r.cancel()
}

// timedRow ends the query's time limit once the row is scanned.
type timedRow struct {
	row    pgx.Row
	cancel context.CancelFunc
}

func (r *timedRow) Scan(dest ...any) error {
	defer r.cancel()

	return r.row.Scan(dest...)
}

// Begin starts a transaction.
func (c *Client) Begin(ctx context.Context) (pgx.Tx, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	return c.pool.Begin(ctx)
}

// Ping checks the connection.
func (c *Client) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.config.ConnTimeout)
	defer cancel()

	return c.pool.Ping(ctx)
}

// Stat returns the pool statistics.
func (c *Client) Stat() *pgxpool.Stat {
	return c.pool.Stat()
}

// Close closes the pool.
func (c *Client) Close() {
	const op = "postgreClient.Close"

	log := c.log.With(slog.String("op", op))
	c.pool.Close()

	log.Info("stopping postgreSQL connection")
}

// MockClient is a mock of PostgresClient for testing.
//
//nolint:dupl // mirrors the PostgresClient interface signatures
type MockClient struct {
	MockExec     func(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	MockQuery    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	MockQueryRow func(ctx context.Context, sql string, args ...any) pgx.Row
	MockBegin    func(ctx context.Context) (pgx.Tx, error)
	MockPing     func(ctx context.Context) error
	MockStat     func() *pgxpool.Stat
	MockClose    func()
}

// Exec runs the SQL statement with the given arguments.
func (m *MockClient) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	return m.MockExec(ctx, sql, arguments...)
}

// Query runs the SQL query and returns the rows.
func (m *MockClient) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return m.MockQuery(ctx, sql, args...)
}

// QueryRow runs the SQL query and returns a single row.
func (m *MockClient) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return m.MockQueryRow(ctx, sql, args...)
}

// Begin starts a transaction.
func (m *MockClient) Begin(ctx context.Context) (pgx.Tx, error) {
	return m.MockBegin(ctx)
}

// Ping checks the connection.
func (m *MockClient) Ping(ctx context.Context) error {
	return m.MockPing(ctx)
}

// Stat returns the pool statistics.
func (m *MockClient) Stat() *pgxpool.Stat {
	return m.MockStat()
}

// Close closes the pool.
func (m *MockClient) Close() {
	m.MockClose()
}
