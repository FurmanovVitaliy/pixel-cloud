package scenarios_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A password changes only with the old one; the hub, having checked the recovery file, sets a
// new one without it, which ends the account's sessions.
func TestChangeAndResetPassword(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, sessions := newService(t)
	activeSession(sessions, "alice-session", 1)
	activeSession(sessions, "alice-laptop", 1)

	token := sessionToken(t, 1, "alice-session")

	require.ErrorIs(t, svc.ChangePassword(ctx, token, "alice-session", "wrong-password", "new-password"), ErrInvalidCredentials)
	require.NoError(t, svc.ChangePassword(ctx, token, "alice-session", "right-password", "new-password"))
	assert.Equal(t, []string{"alice-laptop"}, sessions.revoked, "the change ends the other logins, not this one")

	_, _, err := svc.Login(ctx, "alice@example.com", "right-password", 1, "", "")
	require.ErrorIs(t, err, ErrInvalidCredentials, "the old password no longer opens, and is not asked for")
	_, _, err = svc.Login(ctx, "alice@example.com", "new-password", 1, "", "")
	require.NoError(t, err)

	id, err := svc.RecoveryAccount(ctx, "Alice@Example.com")
	require.NoError(t, err)
	assert.Equal(t, int64(1), id, "the hub resets alice's password once it has checked her file")

	id, err = svc.RecoveryAccount(ctx, "nobody@example.com")
	require.NoError(t, err)
	assert.Zero(t, id, "no such account is told as none, not as an error")

	require.NoError(t, svc.ResetPasswordByRecovery(ctx, 1, "reset-password"))
	_, _, err = svc.Login(ctx, "alice@example.com", "reset-password", 1, "", "")
	require.NoError(t, err)
	assert.Contains(t, sessions.revoked, "alice-session", "the reset ends the sessions")
}

// An account from before the derived password answers a wrong value as any other does: the answer
// does not tell that it exists. It gets its new password by the emailed code.
func TestLogin_AnOldAccountAnswersAsAnyOther(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, sessions := newService(t)
	activeSession(sessions, "alice-session", 1)

	_, _, err := svc.Login(ctx, "alice@example.com", "derived-value", 1, "", "")
	require.ErrorIs(t, err, ErrInvalidCredentials, "an account from before")

	require.NoError(t, svc.ChangePassword(ctx, sessionToken(t, 1, "alice-session"), "alice-session", "right-password", "derived-value"))

	_, _, err = svc.Login(ctx, "alice@example.com", "typo-value", 1, "", "")
	require.ErrorIs(t, err, ErrInvalidCredentials, "a moved account")
}
