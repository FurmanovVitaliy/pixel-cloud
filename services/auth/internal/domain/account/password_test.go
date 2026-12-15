package account

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashPassword_CompareAcceptsTheSameAndRejectsAnother(t *testing.T) {
	t.Parallel()

	hash, err := HashPassword("password")
	require.NoError(t, err)

	assert.NoError(t, ComparePassword([]byte(hash), "password"))
	assert.Error(t, ComparePassword([]byte(hash), "other-password"))
}

func TestHashPassword_UsesDifferentSaltEachTime(t *testing.T) {
	t.Parallel()

	h1, err := HashPassword("same")
	require.NoError(t, err)
	h2, err := HashPassword("same")
	require.NoError(t, err)

	assert.NotEqual(t, h1, h2)
}

func TestNormalizeEmail(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"Bob@Example.COM ":  "bob@example.com", //nolint:gocritic // mapKey: the space is what the test trims
		"\talice@mail.ru\n": "alice@mail.ru",
		"":                  "",
	} {
		assert.Equal(t, want, NormalizeEmail(in), "input %q", in)
	}
}

// A login with an email of no account spends a bcrypt comparison like a wrong password does.
func TestSpendCompare_TakesAsLongAsAComparison(t *testing.T) {
	t.Parallel()

	hash, err := HashPassword("correct horse")
	require.NoError(t, err)

	SpendCompare("warm up") // the decoy hash is made on first use

	start := time.Now()
	_ = ComparePassword([]byte(hash), "wrong")
	compare := time.Since(start)

	spentStart := time.Now()

	SpendCompare("wrong")

	spent := time.Since(spentStart)

	assert.Greater(t, spent, compare/4, "compare %v, spent %v", compare, spent)
}

// bcrypt takes no more than 72 bytes: a longer value is an error, not a hash of its start.
func TestHashPassword_RefusesOver72Bytes(t *testing.T) {
	t.Parallel()

	_, err := HashPassword(strings.Repeat("a", 73))
	require.Error(t, err)
}
