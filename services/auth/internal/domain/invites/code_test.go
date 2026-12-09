package invites_test

import (
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
)

// 16 random bytes encoded with unpadded base32 is exactly 26 chars of [a-z2-7].
var codeShape = regexp.MustCompile(`^[a-z2-7]{26}$`)

func TestNew_ReturnsACodeAndItsStoredHash(t *testing.T) {
	t.Parallel()

	code, hash, err := invites.NewCode()
	require.NoError(t, err)

	assert.Regexp(t, codeShape, code)
	assert.Len(t, hash, 32, "the stored form is a sha256 sum")
	assert.Equal(t, invites.Hash(code), hash)
}

func TestNew_CodesAreDistinct(t *testing.T) {
	t.Parallel()
	// Two draws of 128 random bits collide with probability 2^-128.
	c1, _, err := invites.NewCode()
	require.NoError(t, err)
	c2, _, err := invites.NewCode()
	require.NoError(t, err)

	assert.NotEqual(t, c1, c2)
}

func TestHash_IsCaseAndSpaceInsensitive(t *testing.T) {
	t.Parallel()

	base := invites.Hash("code")

	for variant, want := range map[string][]byte{
		"CODE":     base,
		" code ":   base, //nolint:gocritic // mapKey: the spaces are what the test trims
		"\tcode\n": base,
	} {
		assert.Equal(t, want, invites.Hash(variant), "variant %q", variant)
	}

	assert.NotEqual(t, base, invites.Hash("coded"), "a different code must not hash the same")
}

func TestTTL(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 7*24*time.Hour, invites.TTL)
}
