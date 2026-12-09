package postgres

import (
	"testing"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A Postgres error's detail holds the row's values and its message the schema's names: they go to
// the log, never into the fields the client gets.
func TestUserWriteError_KeepsThePostgresErrorForTheLog(t *testing.T) {
	t.Parallel()

	pgErr := &pgconn.PgError{
		Code:    "23514",
		Message: `new row for relation "users" violates check constraint`,
		Detail:  "Failing row contains (42, someone).",
	}

	err := userWriteError(pgErr)

	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Empty(t, appErr.Fields, "the client gets the Postgres error")
	assert.Equal(t, "Failing row contains (42, someone).", appErr.LogFields()["detail"])
	assert.ErrorIs(t, err, pgErr)
}
