package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The administrator the migrator connects as, apart from the service's role: the service never
// holds these. Without PIXELCLOUD_PG_ADMIN_USER the migrator runs as the service's role, as before,
// and manages no role.
const (
	adminUserEnv         = "PIXELCLOUD_PG_ADMIN_USER"
	adminPasswordFileEnv = "PIXELCLOUD_PG_ADMIN_PASSWORD_FILE" //nolint:gosec // G101: the name of a variable, not a password
)

// roleLimits bound every session of the service's role on the server, whatever the client asks:
// a statement, a wait for a lock, a transaction left open.
var roleLimits = map[string]time.Duration{
	"statement_timeout":                   5 * time.Second,
	"lock_timeout":                        3 * time.Second,
	"idle_in_transaction_session_timeout": 10 * time.Second,
}

// adminCredentials reads the administrator from the environment; ok is false without one.
func adminCredentials() (user, password string, ok bool, err error) {
	user = os.Getenv(adminUserEnv)
	if user == "" {
		return "", "", false, nil
	}

	file := os.Getenv(adminPasswordFileEnv)
	if file == "" {
		return "", "", false, fmt.Errorf("%s needs %s", adminUserEnv, adminPasswordFileEnv)
	}

	data, err := os.ReadFile(file) //nolint:gosec // G304: the path is the operator's
	if err != nil {
		return "", "", false, fmt.Errorf("the administrator's password: %w", err)
	}

	password = strings.TrimSpace(string(data))
	if password == "" {
		return "", "", false, errors.New("the administrator's password file is empty")
	}

	return user, password, true, nil
}

// ensureServiceRole makes role a login role with password that may only read and write the rows of
// the tables the migrations made: no DDL, no other database, nothing of the migrations' own table.
// The limits of roleLimits hold in each of its sessions. Run after the migrations, each time: a new
// table gets its grants, a changed password is set.
func ensureServiceRole(ctx context.Context, pool *pgxpool.Pool, role, password, database, migrationsTable string) error {
	if role == "" || password == "" {
		return errors.New("the service's role needs postgres.username and postgres.password")
	}

	// format %I and %L quote the role, the password and the names on the server: DDL takes no
	// parameters, and nothing here is spliced in by hand.
	statements := []struct {
		sql  string
		args []any
	}{
		{`DO $$ BEGIN
			IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = current_setting('pixelcloud.role')) THEN
				EXECUTE format('CREATE ROLE %I', current_setting('pixelcloud.role'));
			END IF;
		END $$`, nil},
		{`SELECT format('ALTER ROLE %I WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS PASSWORD %L', $1::text, $2::text)`, []any{role, password}},
		{`SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', $1::text)`, []any{database}},
		{`SELECT format('GRANT CONNECT ON DATABASE %I TO %I', $1::text, $2::text)`, []any{database, role}},
		{`SELECT 'REVOKE CREATE ON SCHEMA public FROM PUBLIC'`, nil},
		{`SELECT format('GRANT USAGE ON SCHEMA public TO %I', $1::text)`, []any{role}},
		{`SELECT format('GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %I', $1::text)`, []any{role}},
		{`SELECT format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %I', $1::text)`, []any{role}},
		{`SELECT format('REVOKE ALL ON TABLE %I FROM %I', $1::text, $2::text)`, []any{migrationsTable, role}},
	}

	for name, limit := range roleLimits {
		statements = append(statements, struct {
			sql  string
			args []any
		}{`SELECT format('ALTER ROLE %I SET %I = %L', $1::text, $2::text, $3::text)`, []any{role, name, fmt.Sprintf("%dms", limit.Milliseconds())}})
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT set_config('pixelcloud.role', $1, false)`, role); err != nil {
		return err
	}

	for _, st := range statements {
		sql := st.sql

		if strings.HasPrefix(sql, "SELECT") {
			if err := conn.QueryRow(ctx, sql, st.args...).Scan(&sql); err != nil {
				return fmt.Errorf("the service's role: %w", err)
			}
		}

		if _, err := conn.Exec(ctx, sql); err != nil {
			return fmt.Errorf("the service's role: %w", err)
		}
	}

	return nil
}
