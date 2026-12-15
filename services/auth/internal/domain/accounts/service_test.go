package accounts

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

var errStore = errors.New("store is down")

// users is the accounts by email; each err field fails its call, registerErr the registration.
type users struct {
	byEmail map[string]account.User

	registerErr, getErr, updateErr error
}

func (u *users) Register(_ context.Context, email, username, passHash, _, provider string) error {
	if u.registerErr != nil {
		return u.registerErr
	}

	u.byEmail[email] = account.User{ID: int64(len(u.byEmail) + 1), Email: email, Username: username, PassHash: []byte(passHash), Provider: provider}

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

func (u *users) UserByID(_ context.Context, id int64) (account.User, error) {
	if u.getErr != nil {
		return account.User{}, u.getErr
	}

	for email := range u.byEmail {
		if u.byEmail[email].ID == id {
			return u.byEmail[email], nil
		}
	}

	return account.User{}, account.ErrUserNotFound
}

func (u *users) Update(_ context.Context, id int64, _, _, passHash, _ *string, _ *bool) error {
	if u.updateErr != nil {
		return u.updateErr
	}

	for email := range u.byEmail {
		if user := u.byEmail[email]; user.ID == id {
			user.PassHash = []byte(*passHash)
			u.byEmail[email] = user
		}
	}

	return nil
}

// invites takes the code "good" once.
type invites struct{ used bool }

func (i *invites) Register(_ context.Context, code, _, _, _ string) error {
	if code != "good" || i.used {
		return errors.New("invalid invite")
	}

	i.used = true

	return nil
}

// sessions opens a session per login and knows the access token "alice".
type sessions struct {
	opened int
	ended  []string
	err    error
	endErr error
	user   account.User
}

func (s *sessions) Open(context.Context, account.User, int32, string, string) (account.LoginResponse, error) {
	if s.err != nil {
		return account.LoginResponse{}, s.err
	}

	s.opened++

	return account.LoginResponse{SessionID: "s"}, nil
}

func (s *sessions) VerifyAccess(_ context.Context, accessToken, _ string) (account.User, error) {
	if accessToken != "alice" {
		return account.User{}, account.ErrInvalidToken
	}

	return s.user, nil
}

func (s *sessions) EndAll(_ context.Context, _ int64, keep string) error {
	s.ended = append(s.ended, keep)
	return s.endErr
}

// notices records what it was asked to send.
type notices struct{ sent []string }

func (n *notices) Registered(_ context.Context, email string) {
	n.sent = append(n.sent, "registered "+email)
}

func (n *notices) PasswordChanged(context.Context, account.User) { n.sent = append(n.sent, "changed") }

func (n *notices) PasswordReset(_ context.Context, _ account.User, h string) {
	n.sent = append(n.sent, "reset "+h)
}

type avatars struct{}

func (avatars) WithAvatar(_ context.Context, user account.User) account.User {
	user.SteamAvatar = "steam.png"
	return user
}

// limit refuses an email after failures failures; each err field fails its call.
type limit struct {
	failed   map[string]int
	failures int

	waitErr, failErr, resetErr error
}

func (l *limit) Wait(_ context.Context, email string) (time.Duration, error) {
	if l.waitErr != nil {
		return 0, l.waitErr
	}

	if l.failed[email] >= l.failures {
		return time.Minute, nil
	}

	return 0, nil
}

func (l *limit) Failed(_ context.Context, email string) error {
	l.failed[email]++
	return l.failErr
}

func (l *limit) Reset(_ context.Context, email string) error {
	delete(l.failed, email)
	return l.resetErr
}

type fixture struct {
	svc      *Service
	users    *users
	sessions *sessions
	notices  *notices
	limit    *limit
	invites  *invites
}

// newFixture: alice (1, local, password "pw"), github (2, OAuth), dave (3, local, blocked, "pw").
func newFixture(t *testing.T) *fixture {
	t.Helper()

	hash, err := account.HashPassword("pw")
	require.NoError(t, err)

	f := &fixture{
		users: &users{byEmail: map[string]account.User{
			"alice@example.com":  {ID: 1, Email: "alice@example.com", Provider: account.ProviderLocal, PassHash: []byte(hash)},
			"github@example.com": {ID: 2, Email: "github@example.com", Provider: "github"},
			"dave@example.com":   {ID: 3, Email: "dave@example.com", Provider: account.ProviderLocal, PassHash: []byte(hash), IsBlocked: true},
		}},
		sessions: &sessions{},
		notices:  &notices{},
		limit:    &limit{failed: map[string]int{}, failures: 3},
		invites:  &invites{},
	}
	f.sessions.user = f.users.byEmail["alice@example.com"]
	f.svc = New(slog.New(slog.DiscardHandler), Deps{
		Users: f.users, Sessions: f.sessions, Notices: f.notices, Avatars: avatars{}, Invites: f.invites, LoginLimit: f.limit,
	})

	return f
}

// A new account needs an invite, keeps its email normalized and is told its code.
func TestRegister(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	assert.True(t, f.svc.InviteRequired())
	require.Error(t, f.svc.Register(ctx, "new@example.com", "new", "pw", "bad"))
	require.NoError(t, f.svc.Register(ctx, " New@Example.com ", "new", "pw", "good"))
	assert.Equal(t, []string{"registered new@example.com"}, f.notices.sent)

	// Without invites anyone registers, and the site is told so.
	f.svc.Invites = nil
	assert.False(t, f.svc.InviteRequired())
	require.NoError(t, f.svc.Register(ctx, "open@example.com", "open", "pw", ""))
	assert.Equal(t, account.ProviderLocal, f.users.byEmail["open@example.com"].Provider)

	for err, want := range map[error]error{
		account.ErrEmailAlreadyExists:   ErrEmailAlreadyExists,
		account.ErrUsenameAlreadyExists: ErrUsernameAlreadyExists,
		errStore:                        errStore,
	} {
		f.users.registerErr = err
		require.ErrorIs(t, f.svc.Register(ctx, "x@example.com", "x", "pw", ""), want)
	}

	require.Error(t, f.svc.Register(ctx, "x@example.com", "x", strings.Repeat("a", 73), ""), "a value bcrypt cannot take")
}

func TestRegister_InviteLimit(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	f.limit.failed["invite:good"] = f.limit.failures

	var tooMany *TooManyLoginsError
	require.ErrorAs(t, f.svc.Register(ctx, "new@example.com", "new", "pw", "good"), &tooMany)

	delete(f.limit.failed, "invite:good")
	f.limit.waitErr = errStore
	require.ErrorIs(t, f.svc.Register(ctx, "new@example.com", "new", "pw", "good"), errStore)

	f.limit.waitErr = nil
	f.limit.failErr = errStore
	require.Error(t, f.svc.Register(ctx, "new@example.com", "new", "pw", "bad"))

	f.limit.failErr = nil
	f.limit.resetErr = errStore
	require.NoError(t, f.svc.Register(ctx, "new@example.com", "new", "pw", "good"))
}

// A login opens a session; wrong answers count against the email and stop at the limit.
func TestLogin(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	user, resp, err := f.svc.Login(ctx, "alice@example.com", "pw", 1, "", "")
	require.NoError(t, err)
	assert.Equal(t, "steam.png", user.SteamAvatar)
	assert.Equal(t, "s", resp.SessionID)

	for email, want := range map[string]error{
		"nobody@example.com": account.ErrUnknownUser,
		"github@example.com": account.ErrInvalidCredentials,
		"alice@example.com":  account.ErrInvalidCredentials,
	} {
		_, _, loginErr := f.svc.Login(ctx, email, "wrong", 1, "", "")
		require.ErrorIs(t, loginErr, want, email)
	}

	assert.Equal(t, 1, f.limit.failed["alice@example.com"])

	f.limit.failed["alice@example.com"] = 3

	var tooMany *TooManyLoginsError

	_, _, err = f.svc.Login(ctx, "alice@example.com", "pw", 1, "", "")
	require.ErrorAs(t, err, &tooMany)
	assert.Equal(t, time.Minute, tooMany.RetryAfter)
	assert.Contains(t, tooMany.Error(), "1m0s")

	_, _, err = f.svc.Login(ctx, "dave@example.com", "pw", 1, "", "")
	require.ErrorIs(t, err, account.ErrUserBlocked, "the right password of a blocked account")
}

func TestLogin_Failures(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	f := newFixture(t)
	f.limit.waitErr = errStore
	_, _, err := f.svc.Login(ctx, "alice@example.com", "pw", 1, "", "")
	require.ErrorIs(t, err, errStore)

	f = newFixture(t)
	f.users.getErr = errStore
	_, _, err = f.svc.Login(ctx, "alice@example.com", "pw", 1, "", "")
	require.ErrorIs(t, err, errStore)

	f = newFixture(t)
	f.sessions.err = errStore
	_, _, err = f.svc.Login(ctx, "alice@example.com", "pw", 1, "", "")
	require.ErrorIs(t, err, errStore)

	// A count that fails is only logged.
	f = newFixture(t)
	f.limit.failErr, f.limit.resetErr = errStore, errStore
	_, _, err = f.svc.Login(ctx, "alice@example.com", "wrong", 1, "", "")
	require.ErrorIs(t, err, account.ErrInvalidCredentials)
	_, _, err = f.svc.Login(ctx, "alice@example.com", "pw", 1, "", "")
	require.NoError(t, err)

	// Without a limit nothing is counted.
	f = newFixture(t)
	f.svc.LoginLimit = nil
	_, _, err = f.svc.Login(ctx, "alice@example.com", "wrong", 1, "", "")
	require.ErrorIs(t, err, account.ErrInvalidCredentials)
	_, _, err = f.svc.Login(ctx, "alice@example.com", "pw", 1, "", "")
	require.NoError(t, err)
}

// A changed password ends the other sessions and is told; the old one must be given.
func TestChangePassword(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	require.ErrorIs(t, f.svc.ChangePassword(ctx, "alice", "s", "wrong", "new"), account.ErrInvalidCredentials)
	require.ErrorIs(t, f.svc.ChangePassword(ctx, "nobody", "s", "pw", "new"), account.ErrInvalidToken)

	require.NoError(t, f.svc.ChangePassword(ctx, "alice", "this", "pw", "new"))
	require.NoError(t, account.ComparePassword(f.users.byEmail["alice@example.com"].PassHash, "new"))
	assert.Equal(t, []string{"this"}, f.sessions.ended)
	assert.Equal(t, []string{"changed"}, f.notices.sent)

	require.Error(t, f.svc.ChangePassword(ctx, "alice", "this", "new", strings.Repeat("a", 73)), "a value bcrypt cannot take")

	f.users.updateErr = errStore
	require.ErrorIs(t, f.svc.ChangePassword(ctx, "alice", "this", "new", "newer"), errStore)

	f.users.getErr = errStore
	require.ErrorIs(t, f.svc.ChangePassword(ctx, "alice", "this", "new", "newer"), errStore)
}

// The recovery file resets a local, unblocked account; its existence is not told.
func TestRecovery(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	for email, want := range map[string]int64{"Alice@Example.com": 1, "github@example.com": 0, "dave@example.com": 0, "nobody@example.com": 0} {
		id, err := f.svc.RecoveryAccount(ctx, email)
		require.NoError(t, err, email)
		assert.Equal(t, want, id, email)
	}

	require.NoError(t, f.svc.ResetPasswordByRecovery(ctx, 1, "new"))
	assert.Equal(t, []string{""}, f.sessions.ended, "every session ends")
	assert.Equal(t, []string{"reset with your recovery file"}, f.notices.sent)

	require.ErrorIs(t, f.svc.ResetPasswordByRecovery(ctx, 3, "new"), account.ErrUserBlocked)
	require.ErrorIs(t, f.svc.ResetPasswordByRecovery(ctx, 2, "new"), account.ErrUserBlocked, "no password of its own")

	f.users.updateErr = errStore
	require.ErrorIs(t, f.svc.ResetPasswordByRecovery(ctx, 1, "new"), errStore)

	f.users.getErr = errStore
	require.ErrorIs(t, f.svc.ResetPasswordByRecovery(ctx, 1, "new"), errStore)
	_, err := f.svc.RecoveryAccount(ctx, "alice@example.com")
	require.ErrorIs(t, err, errStore)
}

func TestCheckPassword(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	for _, tc := range []struct {
		id       int64
		password string
		ok       bool
	}{
		{1, "pw", true}, {1, "wrong", false}, {2, "pw", false}, {3, "pw", false}, {9, "pw", false},
	} {
		ok, err := f.svc.CheckPassword(ctx, tc.id, tc.password)
		require.NoError(t, err)
		assert.Equal(t, tc.ok, ok, "%d %s", tc.id, tc.password)
	}

	f.users.getErr = errStore
	_, err := f.svc.CheckPassword(ctx, 1, "pw")
	require.ErrorIs(t, err, errStore)
}
