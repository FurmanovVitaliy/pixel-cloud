package account

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The site shows a linked Steam account's avatar before the OAuth provider's.
func TestShownAvatar(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "github.png", User{Avatar: "github.png"}.ShownAvatar())
	assert.Equal(t, "steam.png", User{Avatar: "github.png", SteamAvatar: "steam.png"}.ShownAvatar())
}

// Only an account with a password of its own confirms its email.
func TestEmailConfirmed(t *testing.T) {
	t.Parallel()

	assert.False(t, User{Provider: ProviderLocal}.EmailConfirmed())
	assert.True(t, User{Provider: ProviderLocal, EmailVerified: true}.EmailConfirmed())
	assert.True(t, User{Provider: "github"}.EmailConfirmed())
}

// A state has 256 random bits in hex and does not repeat.
func TestNewState(t *testing.T) {
	t.Parallel()

	a, err := NewState()
	require.NoError(t, err)
	b, err := NewState()
	require.NoError(t, err)

	assert.Regexp(t, `^[0-9a-f]{64}$`, a)
	assert.NotEqual(t, a, b)
}
