package scenarios_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSteamStore keeps the linked Steam ids; an id another user has is refused.
type fakeSteamStore map[int64]uint64

func (f fakeSteamStore) SetSteamID(_ context.Context, userID int64, steamID uint64) error {
	for other, id := range f {
		if other != userID && id == steamID && steamID != 0 {
			return account.ErrSteamAlreadyLinked
		}
	}

	f[userID] = steamID

	return nil
}

// fakeSteam confirms the answers with "ok", for the account it holds; it records the return
// address of each sign-in page.
type fakeSteam struct {
	account  uint64
	returnTo string
}

func (f *fakeSteam) AuthURL(returnTo, realm string) string {
	f.returnTo = returnTo
	return "https://steam.example/login?realm=" + url.QueryEscape(realm)
}

func (f *fakeSteam) Verify(_ context.Context, answer url.Values, returnTo string) (uint64, error) {
	if answer.Get("ok") != "1" || returnTo != f.returnTo {
		return 0, ErrSteamNotConfirmed
	}

	return f.account, nil
}

func stateOf(t *testing.T, returnTo string) string {
	t.Helper()

	u, err := url.Parse(returnTo)
	require.NoError(t, err)

	return u.Query().Get("state")
}

// The player who starts a link gets the Steam account Steam confirms, once; another logged-in
// player cannot finish it, and an account another player linked is refused.
func TestSteamLink(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, sessions := newService(t)
	users.users["bob@example.com"] = users.users["alice@example.com"]
	bob := users.users["bob@example.com"]
	bob.ID, bob.Username = 2, "bob"
	users.users["bob@example.com"] = bob

	activeSession(sessions, "alice-session", 1)
	activeSession(sessions, "bob-session", 2)

	store, steam := fakeSteamStore{}, &fakeSteam{account: 76561197960287930}
	svc.WithSteam(store, steam, "https://example.com/auth/steam-callback", "https://example.com")

	alice := sessionToken(t, 1, "alice-session")
	confirmed := url.Values{"ok": {"1"}}

	_, err := svc.SteamLink(ctx, alice, "alice-session")
	require.NoError(t, err)
	state := stateOf(t, steam.returnTo)
	assert.Regexp(t, "^[0-9a-f]{64}$", state, "256 random bits")

	_, err = svc.SteamCallback(ctx, sessionToken(t, 2, "bob-session"), "bob-session", state, confirmed)
	require.ErrorIs(t, err, ErrSteamLinkExpired, "another player cannot finish the link")

	_, err = svc.SteamLink(ctx, alice, "alice-session")
	require.NoError(t, err)
	state = stateOf(t, steam.returnTo)
	_, err = svc.SteamCallback(ctx, alice, "alice-session", state, url.Values{})
	require.ErrorIs(t, err, ErrSteamNotConfirmed)

	_, err = svc.SteamLink(ctx, alice, "alice-session")
	require.NoError(t, err)
	state = stateOf(t, steam.returnTo)
	id, err := svc.SteamCallback(ctx, alice, "alice-session", state, confirmed)
	require.NoError(t, err)
	assert.Equal(t, uint64(76561197960287930), id)
	assert.Equal(t, uint64(76561197960287930), store[1])

	_, err = svc.SteamCallback(ctx, alice, "alice-session", state, confirmed)
	require.ErrorIs(t, err, ErrSteamLinkExpired, "a link is finished once")

	_, err = svc.SteamLink(ctx, sessionToken(t, 2, "bob-session"), "bob-session")
	require.NoError(t, err)
	_, err = svc.SteamCallback(ctx, sessionToken(t, 2, "bob-session"), "bob-session", stateOf(t, steam.returnTo), confirmed)
	require.ErrorIs(t, err, ErrSteamAlreadyLinked)

	require.NoError(t, svc.SteamUnlink(ctx, alice, "alice-session"))
	assert.Zero(t, store[1])
}

func TestSteamLink_NotConfigured(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService(t)
	_, err := svc.SteamLink(context.Background(), "token", "session")
	assert.ErrorIs(t, err, ErrSteamNotConfigured)
}

// A GitHub answer with a state nobody started, or one answered already, is a login to start again,
// not a failure inside.
func TestOAuthCallback_UnknownOrUsedStateIsInvalidToken(t *testing.T) {
	t.Parallel()

	svc, _, sessions := newService(t)
	require.NoError(t, sessions.SaveOAuthSession(context.Background(), 1, "github", "goth-session", "used"))
	_, _ = sessions.GetOAuthSession(context.Background(), "github", "used")

	for _, state := range []string{"never-started", "used"} {
		_, _, err := svc.OAuthCallback(context.Background(), "github", "code", state, "", "")
		require.ErrorIs(t, err, ErrInvalidToken, "state %q", state)
	}
}
