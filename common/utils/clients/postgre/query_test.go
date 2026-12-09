//nolint:staticcheck // ST1003: MixedCaps package name; rename deferred to a cross-module pass
package postgreClient

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// testClient is a Client on the database scripts/test-go.sh starts; the test skips without one.
func testClient(t *testing.T) *Client {
	t.Helper()

	dsn := os.Getenv("AUTH_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("AUTH_TEST_POSTGRES_DSN is not set")
	}

	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	return &Client{pool: pool, config: &Config{QueryTimeout: 10 * time.Second}}
}

// A result larger than what arrives with the first read is read after Query returned: the query's
// time limit must last until the rows are closed, not end with Query.
func TestQuery_RowsAreReadAfterItReturns(t *testing.T) {
	t.Parallel()

	c := testClient(t)

	rows, err := c.Query(context.Background(), "SELECT g, repeat('x', 100) FROM generate_series(1, 200000) AS g")
	if err != nil {
		t.Fatal(err)
	}

	n := 0
	for rows.Next() {
		n++
	}

	rows.Close()

	if err := rows.Err(); err != nil {
		t.Fatalf("after %d rows: %v", n, err)
	}

	if n != 200000 {
		t.Fatalf("read %d rows, want 200000", n)
	}
}

func TestQueryRow_IsScannedAfterItReturns(t *testing.T) {
	t.Parallel()

	c := testClient(t)

	var s string
	if err := c.QueryRow(context.Background(), "SELECT repeat('x', 1000000)").Scan(&s); err != nil {
		t.Fatal(err)
	}

	if len(s) != 1000000 {
		t.Fatalf("scanned %d bytes, want 1000000", len(s))
	}
}
