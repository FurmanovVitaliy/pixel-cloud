package oauth

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/markbates/goth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

var (
	errStore    = errors.New("store is down")
	errProvider = errors.New("the provider failed")
)

// provider is an OAuth provider that fails where its name says: "begin", "url", "unmarshal",
// "authorize" or "fetch"; "noemail" answers without an email.
type provider struct{ name string }

func (p *provider) Name() string     { return p.name }
func (p *provider) SetName(n string) { p.name = n }
func (p *provider) Debug(bool)       {}

func (p *provider) fails(step string) bool { return strings.HasSuffix(p.name, "-"+step) }

func (p *provider) BeginAuth(state string) (goth.Session, error) {
	if p.fails("begin") {
		return nil, errProvider
	}

	return &session{provider: p, state: state}, nil
}

func (p *provider) UnmarshalSession(data string) (goth.Session, error) {
	if p.fails("unmarshal") {
		return nil, errProvider
	}

	return &session{provider: p, state: data}, nil
}

func (p *provider) FetchUser(goth.Session) (goth.User, error) {
	if p.fails("fetch") {
		return goth.User{}, errProvider
	}

	if p.fails("noemail") {
		return goth.User{UserID: "42", NickName: "octo"}, nil
	}

	return goth.User{Email: "new@example.com", NickName: "newbie", AvatarURL: "gh.png"}, nil
}

func (p *provider) RefreshToken(string) (*oauth2.Token, error) { return nil, errProvider }
func (p *provider) RefreshTokenAvailable() bool                { return false }

type session struct {
	provider *provider
	state    string
}

func (s *session) GetAuthURL() (string, error) {
	if s.provider.fails("url") {
		return "", errProvider
	}

	return "https://provider.example/authorize?state=" + s.state, nil
}

func (s *session) Marshal() string { return s.state }

func (s *session) Authorize(goth.Provider, goth.Params) (string, error) {
	if s.provider.fails("authorize") {
		return "", errProvider
	}

	return "token", nil
}

func TestMain(m *testing.M) {
	var providers []goth.Provider
	for _, name := range []string{"ok", "p-begin", "p-url", "p-unmarshal", "p-authorize", "p-fetch", "p-noemail"} {
		providers = append(providers, &provider{name: name})
	}

	goth.UseProviders(providers...)
	os.Exit(m.Run())
}

// states keeps the states; taking one deletes it.
type states struct {
	saved           map[string]account.OAuthSession
	saveErr, getErr error
}

func (s *states) SaveOAuthSession(_ context.Context, appID int32, _, data, state string) error {
	if s.saveErr != nil {
		return s.saveErr
	}

	s.saved[state] = account.OAuthSession{Session: data, AppID: appID}

	return nil
}

func (s *states) GetOAuthSession(_ context.Context, _, state string) (account.OAuthSession, error) {
	if s.getErr != nil {
		return account.OAuthSession{}, s.getErr
	}

	one, ok := s.saved[state]
	if !ok {
		return account.OAuthSession{}, account.ErrSessionNotFound
	}

	delete(s.saved, state)

	return one, nil
}

// users is the accounts by email; each err field fails its call.
type users struct {
	byEmail             map[string]account.User
	getErr, registerErr error
}

func (u *users) Register(_ context.Context, email, username, _, avatar, provider string) error {
	if u.registerErr != nil {
		return u.registerErr
	}

	u.byEmail[email] = account.User{ID: int64(len(u.byEmail) + 1), Email: email, Username: username, Avatar: avatar, Provider: provider}

	return nil
}

func (u *users) UserByEmail(_ context.Context, email string) (account.User, error) {
	if u.getErr != nil {
		return account.User{}, u.getErr
	}

	user, ok := u.byEmail[email]
	if !ok {
		return account.User{}, account.ErrUserNotFound
	}

	return user, nil
}

type sessions struct{ err error }

func (s sessions) Open(_ context.Context, user account.User, appID int32, _, _ string) (account.LoginResponse, error) {
	if s.err != nil {
		return account.LoginResponse{}, s.err
	}

	return account.LoginResponse{SessionID: user.Email, ClientAdress: string('0' + appID)}, nil
}

type avatars struct{}

func (avatars) WithAvatar(_ context.Context, user account.User) account.User {
	user.SteamAvatar = "steam.png"
	return user
}

type fixture struct {
	svc      *Service
	states   *states
	users    *users
	sessions *sessions
}

func newFixture() *fixture {
	f := &fixture{
		states: &states{saved: map[string]account.OAuthSession{}},
		users: &users{byEmail: map[string]account.User{
			"local@example.com":   {ID: 100, Email: "local@example.com", Provider: account.ProviderLocal},
			"github@example.com":  {ID: 101, Email: "github@example.com", Provider: "ok"},
			"blocked@example.com": {ID: 102, Email: "blocked@example.com", Provider: "ok", IsBlocked: true},
		}},
		sessions: &sessions{},
	}
	f.svc = New(slog.New(slog.DiscardHandler), f.states, f.users, f.sessions, avatars{})

	return f
}

// begin starts a login with the provider and returns its state.
func (f *fixture) begin(t *testing.T, name string) string {
	t.Helper()

	page, err := f.svc.Begin(context.Background(), name, 1)
	require.NoError(t, err)

	return page[strings.Index(page, "state=")+len("state="):]
}

// An unknown email gets an account when CreatesUsers, named from the provider; the state works once.
func TestCallback_CreatesAnAccount(t *testing.T) {
	t.Parallel()

	f := newFixture()
	f.svc.CreatesUsers(true)

	ctx := context.Background()

	state := f.begin(t, "OK")
	user, resp, err := f.svc.Callback(ctx, "ok", "code", state, "ip", "agent")
	require.NoError(t, err)
	assert.Equal(t, "newbie", user.Username)
	assert.Equal(t, "gh.png", user.Avatar)
	assert.Equal(t, "steam.png", user.SteamAvatar)
	assert.Equal(t, "new@example.com", resp.SessionID)

	_, _, err = f.svc.Callback(ctx, "ok", "code", state, "ip", "agent")
	require.ErrorIs(t, err, account.ErrInvalidToken, "a state answered already")
}

// A provider without the email names the account by its id, and the account the provider's.
func TestCallback_WithoutAnEmail(t *testing.T) {
	t.Parallel()

	f := newFixture()
	f.svc.CreatesUsers(true)

	user, _, err := f.svc.Callback(context.Background(), "p-noemail", "code", f.begin(t, "p-noemail"), "", "")
	require.NoError(t, err)
	assert.Equal(t, "p-noemail_42@oauth.mock", user.Email)
	assert.Equal(t, "octo", user.Username)
}

// An existing OAuth account logs in; a password account, a blocked one and, in a closed circle,
// a new email do not.
func TestCallback_TheAccount(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	for email, want := range map[string]error{
		"github@example.com":  nil,
		"local@example.com":   ErrLocalAccountExists,
		"blocked@example.com": account.ErrUserBlocked,
		"new@example.com":     ErrRegistrationClosed,
	} {
		f := newFixture()
		if email != "new@example.com" {
			f.users.byEmail["new@example.com"] = f.users.byEmail[email]
		}

		_, _, err := f.svc.Callback(ctx, "ok", "code", f.begin(t, "ok"), "", "")
		if want == nil {
			require.NoError(t, err, email)
		} else {
			require.ErrorIs(t, err, want, email)
		}
	}
}

func TestBegin_Refusals(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()

	_, err := f.svc.Begin(ctx, "google", 1)
	require.ErrorIs(t, err, ErrProviderNotSupported)

	for _, name := range []string{"p-begin", "p-url"} {
		_, err = f.svc.Begin(ctx, name, 1)
		require.ErrorIs(t, err, errProvider, name)
	}

	f.states.saveErr = errStore
	_, err = f.svc.Begin(ctx, "ok", 1)
	require.ErrorIs(t, err, errStore)
}

func TestCallback_Failures(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	for _, name := range []string{"p-unmarshal", "p-authorize", "p-fetch"} {
		f := newFixture()
		_, _, err := f.svc.Callback(ctx, name, "code", f.begin(t, name), "", "")
		require.ErrorIs(t, err, errProvider, name)
	}

	f := newFixture()
	state := f.begin(t, "ok")
	_, _, err := f.svc.Callback(ctx, "gone", "code", state, "", "")
	require.Error(t, err, "a provider no longer registered")

	f = newFixture()
	f.states.getErr = errStore
	_, _, err = f.svc.Callback(ctx, "ok", "code", "s", "", "")
	require.ErrorIs(t, err, errStore)

	f = newFixture()
	f.users.getErr = errStore
	_, _, err = f.svc.Callback(ctx, "ok", "code", f.begin(t, "ok"), "", "")
	require.ErrorIs(t, err, errStore)

	f = newFixture()
	f.svc.CreatesUsers(true)
	f.users.registerErr = errStore
	_, _, err = f.svc.Callback(ctx, "ok", "code", f.begin(t, "ok"), "", "")
	require.ErrorIs(t, err, errStore)

	f = newFixture()
	f.sessions.err = errStore
	f.users.byEmail["new@example.com"] = f.users.byEmail["github@example.com"]
	_, _, err = f.svc.Callback(ctx, "ok", "code", f.begin(t, "ok"), "", "")
	require.ErrorIs(t, err, errStore)
}
