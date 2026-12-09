package scenarios_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Each exchange gives a new refresh token ending with the session; the one exchanged a moment ago
// still gives an access token but no new refresh token (a second tab), and once that grace is gone
// it ends the session (someone else holds the tokens).
func TestRefreshToken_Rotates(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, sessions := newService(t)

	_, login, err := svc.Login(ctx, "alice@example.com", "right-password", 1, "", "")
	require.NoError(t, err)

	first, err := svc.RefreshToken(ctx, login.RefreshToken, "", "")
	require.NoError(t, err)
	require.NotEmpty(t, first.RefreshToken)
	assert.NotEqual(t, login.RefreshToken, first.RefreshToken)
	assert.Equal(t, login.RefreshTokenExpiresAt.Unix(), first.RefreshTokenExpiresAt.Unix(), "the session's end does not move")
	assert.NotEmpty(t, first.AccessToken)

	again, err := svc.RefreshToken(ctx, login.RefreshToken, "", "")
	require.NoError(t, err, "a tab exchanging the same token a moment later")
	assert.Empty(t, again.RefreshToken)
	assert.NotEmpty(t, again.AccessToken)

	second, err := svc.RefreshToken(ctx, first.RefreshToken, "", "")
	require.NoError(t, err)
	require.NotEmpty(t, second.RefreshToken)

	sessions.noGrace = true

	_, err = svc.RefreshToken(ctx, login.RefreshToken, "", "")
	require.ErrorIs(t, err, ErrSessionRevoked, "an old token used again")
	assert.Contains(t, sessions.revoked, login.SessionID)
}
