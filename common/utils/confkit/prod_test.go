package confkit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProdIssues(t *testing.T) {
	t.Parallel()

	var p ProdIssues
	require.NoError(t, p.Err(), "no issues, no error")

	p.Require(true, "never recorded")
	p.Require(false, "tls is off")
	p.Secret("redis.password", "", 16)
	p.Secret("postgres.password", "qwerty", 1)
	p.Secret("app.secret", "CHANGE_ME", 1)
	p.Secret("other.secret", "short", 16)
	p.Secret("good.secret", "test-secret-0000000000000000000a", 32)

	assert.Equal(t, ProdIssues{
		"tls is off",
		"redis.password is empty",
		"postgres.password is a development value",
		"app.secret is a development value",
		"other.secret is shorter than the minimum",
	}, p)
	assert.ErrorContains(t, p.Err(), "tls is off; redis.password is empty")
}
