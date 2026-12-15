package sessions

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSecret_IsHexOfTheRightLength(t *testing.T) {
	t.Parallel()

	for n, wantLen := range map[int]int{0: 0, 1: 2, 16: 32, 32: 64} {
		got, err := newSecret(n)
		require.NoError(t, err, "length %d", n)
		assert.Len(t, got, wantLen, "length %d", n)

		if n > 0 {
			assert.Regexp(t, `^[0-9a-f]+$`, got, "length %d", n)
		}
	}
}

func TestHashToken_IsASha256HexDigest(t *testing.T) {
	t.Parallel()
	// sha256("hello"), fixed reference.
	assert.Equal(t,
		"2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		hashToken("hello"),
	)
	assert.NotEqual(t, hashToken("hello"), hashToken("hellO"))
}

func TestNewID_IsAV4UUID(t *testing.T) {
	t.Parallel()

	id, err := newID()
	require.NoError(t, err)

	parsed, err := uuid.Parse(id)
	require.NoError(t, err)
	assert.Equal(t, 4, int(parsed.Version()))

	id2, err := newID()
	require.NoError(t, err)
	assert.NotEqual(t, id, id2)
}
