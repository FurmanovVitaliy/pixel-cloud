package sessions

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
)

// An app is read once and carries the secret of the config; an app without a secret, or unknown
// to the database, is ErrAppNotFound.
func TestApp(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	app, err := f.svc.App(ctx, appID)
	require.NoError(t, err)
	assert.Equal(t, appSecret, app.Secret)

	_, err = f.svc.App(ctx, appID)
	require.NoError(t, err)
	assert.Equal(t, 1, f.apps.reads, "the second time comes from the cache")

	_, err = f.svc.App(ctx, 9)
	require.ErrorIs(t, err, ErrAppNotFound, "no secret")

	f.svc.appSecrets[7] = "s"
	_, err = f.svc.App(ctx, 7)
	require.ErrorIs(t, err, ErrAppNotFound, "a secret, but no app in the database")

	f.apps.err = errStore
	_, err = f.svc.App(ctx, 2)
	require.ErrorIs(t, err, errStore)
}

// A session keeps the device and the country, the hash of its refresh token, never the token.
func TestOpen(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.svc.WithPlaces(place{})

	resp := f.open(t, 1)
	one := f.store.sessions[resp.SessionID]
	assert.Equal(t, "Firefox on Linux", one.Device)
	assert.Equal(t, "DE", one.Country)
	assert.Equal(t, hashToken(resp.RefreshToken), f.store.hashes[resp.SessionID])
	assert.Equal(t, "https://site.example", resp.ClientAdress)

	claims, err := token.VerifyAccessToken(resp.AccessToken, appSecret)
	require.NoError(t, err)
	assert.Equal(t, resp.SessionID, claims.SID)
}

func TestOpen_Refusals(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	_, err := f.svc.Open(ctx, f.users.byID[1], 9, "", "")
	require.ErrorIs(t, err, ErrAppNotFound)

	f.store.createErr = errStore
	_, err = f.svc.Open(ctx, f.users.byID[1], appID, "", "")
	require.ErrorIs(t, err, errStore)
}

// A refresh gives a new access token and a new refresh token, records the activity and names a
// session whose device was unknown.
func TestRefresh(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	resp, err := f.svc.Open(ctx, f.users.byID[1], appID, "", "")
	require.NoError(t, err)
	assert.Equal(t, unknownDevice, f.store.sessions[resp.SessionID].Device)

	next, err := f.svc.Refresh(ctx, resp.RefreshToken, "Mozilla/5.0 (Windows NT 10.0) Chrome/120.0")
	require.NoError(t, err)
	assert.NotEmpty(t, next.AccessToken)
	assert.NotEqual(t, resp.RefreshToken, next.RefreshToken)
	assert.Equal(t, "Chrome on Windows", f.store.sessions[resp.SessionID].Device)
	assert.NotNil(t, f.store.sessions[resp.SessionID].UpdatedAt)

	// The old token again: someone else holds the session's tokens, and it ends.
	_, err = f.svc.Refresh(ctx, resp.RefreshToken, "")
	require.ErrorIs(t, err, ErrSessionRevoked)
	assert.Equal(t, int32(1), f.store.sessions[resp.SessionID].Status)
}

// Within the grace the old token gets an access token and no new refresh token.
func TestRefresh_Grace(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	resp := f.open(t, 1)
	f.store.rotation = account.RefreshGrace

	next, err := f.svc.Refresh(context.Background(), resp.RefreshToken, "")
	require.NoError(t, err)
	assert.NotEmpty(t, next.AccessToken)
	assert.Empty(t, next.RefreshToken)
}

// A known device is not renamed, and a failure to touch or name the session does not fail the
// refresh.
func TestRefresh_KeepsTheDeviceAndSurvivesTheLog(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	resp := f.open(t, 1)
	f.store.touchErr = errStore

	_, err := f.svc.Refresh(context.Background(), resp.RefreshToken, "Mozilla/5.0 (Windows NT 10.0) Chrome/120.0")
	require.NoError(t, err)
	assert.Equal(t, "Firefox on Linux", f.store.sessions[resp.SessionID].Device)

	f.store.rotation = account.RefreshGrace
	f.store.nameErr = errStore
	one := f.store.sessions[resp.SessionID]
	one.Device = ""
	f.store.sessions[resp.SessionID] = one

	_, err = f.svc.Refresh(context.Background(), resp.RefreshToken, "Mozilla/5.0 (Windows NT 10.0) Chrome/120.0")
	require.NoError(t, err)

	_, err = f.svc.Refresh(context.Background(), resp.RefreshToken, "curl/8")
	require.NoError(t, err, "a user agent that names nothing leaves the session as it is")
}

func TestRefresh_Refusals(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	f := newFixture(t)
	_, err := f.svc.Refresh(ctx, "not a token", "")
	require.ErrorIs(t, err, account.ErrInvalidToken)

	foreign, _, err := token.CreateRefreshToken(1, appID, "no-such-session", time.Hour, "secret")
	require.NoError(t, err)
	_, err = f.svc.Refresh(ctx, foreign, "")
	require.ErrorIs(t, err, account.ErrUnknownSession)

	resp := f.open(t, 1)
	forged, _, err := token.CreateRefreshToken(1, appID, resp.SessionID, time.Hour, "not-the-secret")
	require.NoError(t, err)
	_, err = f.svc.Refresh(ctx, forged, "")
	require.ErrorIs(t, err, account.ErrInvalidToken)

	f.store.rotateErr = errStore
	_, err = f.svc.Refresh(ctx, resp.RefreshToken, "")
	require.ErrorIs(t, err, errStore)

	f.store.rotateErr = nil
	f.store.rotation = account.RefreshReused
	f.store.revokeErr = errStore
	_, err = f.svc.Refresh(ctx, resp.RefreshToken, "")
	require.ErrorIs(t, err, errStore, "a reused token whose session cannot be ended")

	f.store.revokeErr = nil
	revoked := f.open(t, 1)
	require.NoError(t, f.svc.Logout(ctx, revoked.SessionID))
	_, err = f.svc.Refresh(ctx, revoked.RefreshToken, "")
	require.ErrorIs(t, err, ErrSessionRevoked)
}

func TestRefresh_TheUser(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	for _, tc := range []struct {
		name   string
		change func(f *fixture, userID int64)
		want   error
	}{
		{"deleted", func(f *fixture, id int64) { delete(f.users.byID, id) }, account.ErrUnknownUser},
		{"blocked", func(f *fixture, id int64) { u := f.users.byID[id]; u.IsBlocked = true; f.users.byID[id] = u }, account.ErrUserBlocked},
		{"unreadable", func(f *fixture, _ int64) { f.users.err = errStore }, errStore},
		{"app gone", func(f *fixture, _ int64) { f.svc.appSecrets[appID] = "" }, ErrAppNotFound},
	} {
		f := newFixture(t)
		resp := f.open(t, 1)
		tc.change(f, 1)

		_, err := f.svc.Refresh(ctx, resp.RefreshToken, "")
		require.ErrorIs(t, err, tc.want, tc.name)
	}
}

// VerifyAccess and Me: the token of a live session of a user not blocked; VerifyAccess also asks
// for a confirmed email when ConfirmedOnly.
func TestVerifyAccess(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.svc.WithAvatars(avatar{}).ConfirmedOnly(true)

	ctx := context.Background()

	alice := f.open(t, 1)
	user, err := f.svc.VerifyAccess(ctx, alice.AccessToken, alice.SessionID)
	require.NoError(t, err)
	assert.Equal(t, "steam.png", user.SteamAvatar)

	carol := f.open(t, 3)
	_, err = f.svc.VerifyAccess(ctx, carol.AccessToken, carol.SessionID)
	require.ErrorIs(t, err, ErrEmailNotVerified)

	_, err = f.svc.Me(ctx, carol.AccessToken, carol.SessionID)
	require.NoError(t, err, "Me lets an unconfirmed account through")

	dave := f.open(t, 4)
	_, err = f.svc.Me(ctx, dave.AccessToken, dave.SessionID)
	require.ErrorIs(t, err, account.ErrUserBlocked)
}

func TestMe_Refusals(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()
	alice := f.open(t, 1)
	bob := f.open(t, 2)

	for name, tc := range map[string]struct {
		token, session string
		want           error
	}{
		"garbage":               {"garbage", alice.SessionID, account.ErrInvalidToken},
		"another secret":        {accessToken(t, 1, alice.SessionID, "not-the-secret", 0), alice.SessionID, account.ErrInvalidToken},
		"an unknown session":    {alice.AccessToken, "no-such", ErrSessionRevoked},
		"another user's":        {alice.AccessToken, bob.SessionID, ErrSessionRevoked},
		"a token of a session":  {accessToken(t, 1, "other", appSecret, 0), alice.SessionID, ErrSessionRevoked},
		"of an unknown app":     {mustToken(t, 1, 9, alice.SessionID), alice.SessionID, account.ErrInvalidToken},
		"of a user now deleted": {accessToken(t, 5, "s5", appSecret, 0), "s5", account.ErrInvalidToken},
	} {
		if name == "of a user now deleted" {
			f.store.sessions["s5"] = account.Session{ID: "s5", UserID: 5, AppID: appID}
		}

		_, err := f.svc.Me(ctx, tc.token, tc.session)
		require.ErrorIs(t, err, tc.want, name)
	}

	f.store.getErr = errStore
	_, err := f.svc.Me(ctx, alice.AccessToken, alice.SessionID)
	require.ErrorIs(t, err, errStore)

	f.store.getErr = nil
	f.users.err = errStore
	_, err = f.svc.Me(ctx, alice.AccessToken, alice.SessionID)
	require.ErrorIs(t, err, errStore)

	f.users.err = nil
	f.apps.err = errStore
	f.svc.cache.Clear()
	_, err = f.svc.Me(ctx, alice.AccessToken, alice.SessionID)
	require.ErrorIs(t, err, errStore)
}

func mustToken(t *testing.T, userID int64, app int32, sessionID string) string {
	t.Helper()

	signed, _, err := token.CreateAccessToken(userID, app, sessionID, "", 0, time.Minute, appSecret)
	require.NoError(t, err)

	return signed
}

// Admin reads the role from the database: an ADMIN's token passes, a player's does not, and a
// token of another app is refused.
func TestAdmin(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	bob := f.open(t, 2)
	user, err := f.svc.Admin(ctx, appID, bob.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, int64(2), user.ID)

	alice := f.open(t, 1)
	_, err = f.svc.Admin(ctx, appID, alice.AccessToken)
	require.ErrorIs(t, err, ErrNotAdmin)

	_, err = f.svc.Admin(ctx, 2, bob.AccessToken)
	require.ErrorIs(t, err, account.ErrInvalidToken)

	_, err = f.svc.Admin(ctx, appID, "garbage")
	require.ErrorIs(t, err, account.ErrInvalidToken)

	require.NoError(t, f.svc.Logout(ctx, bob.SessionID))
	_, err = f.svc.Admin(ctx, appID, bob.AccessToken)
	require.ErrorIs(t, err, ErrSessionRevoked)
}

// A token that still says ADMIN does not pass when the stored role is a player's.
func TestAdmin_RefusesATokenThatClaimsAdmin(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	alice := f.open(t, 1)
	claimed := accessToken(t, 1, alice.SessionID, appSecret, account.RoleAdmin)

	_, err := f.svc.Admin(context.Background(), appID, claimed)

	require.ErrorIs(t, err, ErrNotAdmin)
}

func TestSessionAlive(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()
	alice := f.open(t, 1)
	dave := f.open(t, 4)

	for name, tc := range map[string]struct {
		user    int64
		session string
		alive   bool
	}{
		"alive":          {1, alice.SessionID, true},
		"unknown":        {1, "no-such", false},
		"another user's": {2, alice.SessionID, false},
		"blocked":        {4, dave.SessionID, false},
	} {
		alive, err := f.svc.SessionAlive(ctx, tc.user, tc.session)
		require.NoError(t, err, name)
		assert.Equal(t, tc.alive, alive, name)
	}

	delete(f.users.byID, 1)
	alive, err := f.svc.SessionAlive(ctx, 1, alice.SessionID)
	require.NoError(t, err)
	assert.False(t, alive, "a deleted user")

	f.users.err = errStore
	_, err = f.svc.SessionAlive(ctx, 4, dave.SessionID)
	require.ErrorIs(t, err, errStore)

	f.store.getErr = errStore
	_, err = f.svc.SessionAlive(ctx, 4, dave.SessionID)
	require.ErrorIs(t, err, errStore)
}

// The list names a session's last activity, its creation when it has none, and an unknown device.
func TestList(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()
	alice := f.open(t, 1)
	f.store.sessions["older"] = account.Session{ID: "older", UserID: 1, AppID: appID, CreatedAt: time.Unix(1_700_000_000, 0)}
	now := time.Now()
	one := f.store.sessions[alice.SessionID]
	one.UpdatedAt = &now
	f.store.sessions[alice.SessionID] = one

	list, err := f.svc.List(ctx, alice.AccessToken, appID)
	require.NoError(t, err)
	require.Len(t, list, 2)

	byID := map[string]account.SessionResponce{}
	for _, s := range list {
		byID[s.SessionID] = s
	}

	assert.Equal(t, now, byID[alice.SessionID].LastActivity)
	assert.Equal(t, time.Unix(1_700_000_000, 0), byID["older"].LastActivity)
	assert.Equal(t, unknownDevice, byID["older"].UserDevice)

	f.store.listErr = errStore
	_, err = f.svc.List(ctx, alice.AccessToken, appID)
	require.ErrorIs(t, err, errStore)

	_, err = f.svc.List(ctx, "garbage", appID)
	require.ErrorIs(t, err, account.ErrInvalidToken)

	_, err = f.svc.List(ctx, alice.AccessToken, 9)
	require.ErrorIs(t, err, ErrAppNotFound)
}

// A player ends their own sessions only: another's looks missing.
func TestRevoke(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()
	alice := f.open(t, 1)
	bob := f.open(t, 2)

	require.ErrorIs(t, f.svc.Revoke(ctx, alice.AccessToken, appID, bob.SessionID), account.ErrUnknownSession)
	require.ErrorIs(t, f.svc.Revoke(ctx, alice.AccessToken, appID, "no-such"), account.ErrUnknownSession)
	require.ErrorIs(t, f.svc.Revoke(ctx, "garbage", appID, alice.SessionID), account.ErrInvalidToken)

	require.NoError(t, f.svc.Revoke(ctx, alice.AccessToken, appID, alice.SessionID))
	assert.Equal(t, int32(1), f.store.sessions[alice.SessionID].Status)

	f.store.revokeErr = errStore
	require.ErrorIs(t, f.svc.Revoke(ctx, bob.AccessToken, appID, bob.SessionID), errStore)
	require.ErrorIs(t, f.svc.Logout(ctx, bob.SessionID), errStore)

	f.store.revokeErr = nil
	f.store.getErr = errStore
	require.ErrorIs(t, f.svc.Revoke(ctx, bob.AccessToken, appID, bob.SessionID), errStore)
}

// RevokeApp ends the sessions of one app, RevokeAll every one, EndAll every one but kept; a
// session that does not end does not stop the others.
func TestRevokeAll(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()
	first := f.open(t, 1)
	second := f.open(t, 1)
	f.store.sessions["other-app"] = account.Session{ID: "other-app", UserID: 1, AppID: 2}

	require.NoError(t, f.svc.RevokeApp(ctx, first.AccessToken, appID, 2))
	assert.Equal(t, int32(1), f.store.sessions["other-app"].Status)
	assert.Zero(t, f.store.sessions[first.SessionID].Status)

	require.NoError(t, f.svc.EndAll(ctx, 1, first.SessionID))
	assert.Zero(t, f.store.sessions[first.SessionID].Status, "kept")
	assert.Equal(t, int32(1), f.store.sessions[second.SessionID].Status)

	require.NoError(t, f.svc.RevokeAll(ctx, first.AccessToken, appID))
	assert.Equal(t, int32(1), f.store.sessions[first.SessionID].Status)

	f.store.revokeErr = errStore
	require.NoError(t, f.svc.EndAll(ctx, 1, ""), "a session that does not end is logged")

	f.store.listErr = errStore
	require.ErrorIs(t, f.svc.EndAll(ctx, 1, ""), errStore)
	require.ErrorIs(t, f.svc.RevokeAll(ctx, "garbage", appID), account.ErrInvalidToken)
	require.ErrorIs(t, f.svc.RevokeApp(ctx, "garbage", appID, 2), account.ErrInvalidToken)
}
