package steam

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

var errStore = errors.New("store is down")

// access knows the tokens "alice" (1) and "bob" (2).
type access struct{}

func (access) VerifyAccess(_ context.Context, accessToken, _ string) (account.User, error) {
	switch accessToken {
	case "alice":
		return account.User{ID: 1}, nil
	case "bob":
		return account.User{ID: 2}, nil
	}

	return account.User{}, account.ErrInvalidToken
}

// states keeps the states; taking one deletes it.
type states struct {
	saved   map[string]account.OAuthSession
	saveErr error
}

func (s *states) SaveOAuthSession(_ context.Context, appID int32, _, session, state string) error {
	if s.saveErr != nil {
		return s.saveErr
	}

	s.saved[state] = account.OAuthSession{Session: session, AppID: appID}

	return nil
}

func (s *states) GetOAuthSession(_ context.Context, _, state string) (account.OAuthSession, error) {
	one, ok := s.saved[state]
	if !ok {
		return account.OAuthSession{}, account.ErrSessionNotFound
	}

	delete(s.saved, state)

	return one, nil
}

// store links one Steam account per user; another user's is refused.
type store struct {
	linked map[int64]uint64
	err    error
}

func (s *store) SetSteamID(_ context.Context, userID int64, steamID uint64) error {
	if s.err != nil {
		return s.err
	}

	for other, id := range s.linked {
		if other != userID && id == steamID && steamID != 0 {
			return account.ErrSteamAlreadyLinked
		}
	}

	s.linked[userID] = steamID

	return nil
}

// verifier confirms an answer with ok=1 for the account 76561198000000001, for the return
// address of its last sign-in page.
type verifier struct{ returnTo string }

func (v *verifier) AuthURL(returnTo, realm string) string {
	v.returnTo = returnTo
	return "https://steam.example/login?realm=" + url.QueryEscape(realm)
}

func (v *verifier) Verify(_ context.Context, answer url.Values, returnTo string) (uint64, error) {
	if answer.Get("ok") != "1" || returnTo != v.returnTo {
		return 0, errors.New("not confirmed")
	}

	return 76561198000000001, nil
}

// avatars knows the avatar of every account; err fails it.
type avatars struct{ err error }

func (a avatars) Avatar(context.Context, uint64) (string, error) {
	if a.err != nil {
		return "", a.err
	}

	return "steam.png", nil
}

type fixture struct {
	svc      *Service
	states   *states
	store    *store
	verifier *verifier
}

func newFixture() *fixture {
	f := &fixture{states: &states{saved: map[string]account.OAuthSession{}}, store: &store{linked: map[int64]uint64{}}, verifier: &verifier{}}
	f.svc = New(slog.New(slog.DiscardHandler), access{}, f.states, f.store, f.verifier,
		Config{ReturnTo: "https://site.example/auth/steam-callback", Realm: "https://site.example"})

	return f
}

func stateOf(t *testing.T, returnTo string) string {
	t.Helper()

	u, err := url.Parse(returnTo)
	require.NoError(t, err)

	return u.Query().Get("state")
}

// The player who starts a link gets the account Steam confirms, once; another player cannot
// finish it, and an account another player linked is refused.
func TestLink(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()
	ok := url.Values{"ok": {"1"}}

	page, err := f.svc.Link(ctx, "alice", "s")
	require.NoError(t, err)
	assert.Contains(t, page, "realm=https%3A%2F%2Fsite.example")

	state := stateOf(t, f.verifier.returnTo)
	_, err = f.svc.Callback(ctx, "bob", "s", state, ok)
	require.ErrorIs(t, err, ErrLinkExpired, "bob cannot finish alice's link, and the state is spent")

	_, err = f.svc.Link(ctx, "alice", "s")
	require.NoError(t, err)
	state = stateOf(t, f.verifier.returnTo)

	id, err := f.svc.Callback(ctx, "alice", "s", state, ok)
	require.NoError(t, err)
	assert.Equal(t, uint64(76561198000000001), f.store.linked[1])
	assert.Equal(t, id, f.store.linked[1])

	_, err = f.svc.Callback(ctx, "alice", "s", state, ok)
	require.ErrorIs(t, err, ErrLinkExpired, "a state works once")

	_, err = f.svc.Link(ctx, "bob", "s")
	require.NoError(t, err)
	_, err = f.svc.Callback(ctx, "bob", "s", stateOf(t, f.verifier.returnTo), ok)
	require.ErrorIs(t, err, ErrAlreadyLinked)

	require.NoError(t, f.svc.Unlink(ctx, "alice", "s"))
	assert.Zero(t, f.store.linked[1])
}

func TestLink_Refusals(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()

	_, err := f.svc.Link(ctx, "nobody", "s")
	require.ErrorIs(t, err, account.ErrInvalidToken)
	_, err = f.svc.Callback(ctx, "nobody", "s", "x", nil)
	require.ErrorIs(t, err, account.ErrInvalidToken)
	require.ErrorIs(t, f.svc.Unlink(ctx, "nobody", "s"), account.ErrInvalidToken)

	_, err = f.svc.Link(ctx, "alice", "s")
	require.NoError(t, err)
	_, err = f.svc.Callback(ctx, "alice", "s", stateOf(t, f.verifier.returnTo), url.Values{"ok": {"0"}})
	require.ErrorIs(t, err, ErrNotConfirmed)

	_, err = f.svc.Link(ctx, "alice", "s")
	require.NoError(t, err)
	f.store.err = errStore
	_, err = f.svc.Callback(ctx, "alice", "s", stateOf(t, f.verifier.returnTo), url.Values{"ok": {"1"}})
	require.ErrorIs(t, err, errStore)

	f.states.saveErr = errStore
	_, err = f.svc.Link(ctx, "alice", "s")
	require.ErrorIs(t, err, errStore)
}

// Steam switched off is a nil *Service: every call says so, and no avatar is added.
func TestOff(t *testing.T) {
	t.Parallel()

	var off *Service

	ctx := context.Background()

	_, err := off.Link(ctx, "alice", "s")
	require.ErrorIs(t, err, ErrNotConfigured)
	_, err = off.Callback(ctx, "alice", "s", "x", nil)
	require.ErrorIs(t, err, ErrNotConfigured)
	require.ErrorIs(t, off.Unlink(ctx, "alice", "s"), ErrNotConfigured)
	assert.Empty(t, off.WithAvatar(ctx, account.User{SteamID: 1}).SteamAvatar)
}

// A linked account shows Steam's avatar; without a key, a link or Steam's answer, none.
func TestWithAvatar(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()
	linked := account.User{ID: 1, SteamID: 1}

	assert.Empty(t, f.svc.WithAvatar(ctx, linked).SteamAvatar, "no Web API key")

	f.svc.WithAvatars(avatars{})
	assert.Equal(t, "steam.png", f.svc.WithAvatar(ctx, linked).SteamAvatar)
	assert.Empty(t, f.svc.WithAvatar(ctx, account.User{ID: 2}).SteamAvatar, "nothing linked")

	f.svc.WithAvatars(avatars{err: errStore})
	assert.Empty(t, f.svc.WithAvatar(ctx, linked).SteamAvatar)
}
