package mailing

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

var errStore = errors.New("store is down")

// users is the accounts by email; err fails every read, updateErr every write.
type users struct {
	byEmail   map[string]account.User
	passwords map[int64]string
	err       error
	updateErr error
}

func (u *users) UserByEmail(_ context.Context, email string) (account.User, error) {
	if u.err != nil {
		return account.User{}, u.err
	}

	user, ok := u.byEmail[email]
	if !ok {
		return account.User{}, account.ErrUserNotFound
	}

	return user, nil
}

func (u *users) UserByID(_ context.Context, id int64) (account.User, error) {
	if u.err != nil {
		return account.User{}, u.err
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

	u.passwords[id] = *passHash

	return nil
}

// codes keeps the codes in memory; each err field fails its call.
type codes struct {
	mu       sync.Mutex
	tokens   map[string][]Token
	verified map[int64]bool

	addErr, lastErr, countErr, takeErr, deleteErr, verifyErr error
	limitFull                                                bool
}

func newCodes() *codes {
	return &codes{tokens: map[string][]Token{}, verified: map[int64]bool{}}
}

func (c *codes) AddEmailToken(_ context.Context, userID int64, kind string, hash []byte, expiresAt time.Time) error {
	if c.addErr != nil {
		return c.addErr
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.tokens[kind] = append(c.tokens[kind], Token{UserID: userID, Hash: hash, CreatedAt: time.Now(), ExpiresAt: expiresAt})

	return nil
}

func (c *codes) AddEmailTokenWithinLimit(_ context.Context, userID int64, kind string, hash []byte, expiresAt, _ time.Time, limit int) (bool, error) {
	if c.addErr != nil {
		return false, c.addErr
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.limitFull || len(c.tokens[kind]) >= limit {
		return false, nil
	}

	c.tokens[kind] = append(c.tokens[kind], Token{UserID: userID, Hash: hash, CreatedAt: time.Now(), ExpiresAt: expiresAt})

	return true, nil
}

func (c *codes) LastEmailToken(_ context.Context, _ int64, kind string) (Token, error) {
	if c.lastErr != nil {
		return Token{}, c.lastErr
	}

	list := c.tokens[kind]
	if len(list) == 0 {
		return Token{}, account.ErrTokenNotFound
	}

	return list[len(list)-1], nil
}

func (c *codes) CountEmailTokensSince(_ context.Context, _ int64, kind string, _ time.Time) (int, error) {
	if c.countErr != nil {
		return 0, c.countErr
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.tokens[kind]), nil
}

func (c *codes) TakeEmailTokenAttempt(_ context.Context, _ int64, kind string, maxAttempts int) (Token, error) {
	if c.takeErr != nil {
		return Token{}, c.takeErr
	}

	list := c.tokens[kind]
	if len(list) == 0 || list[len(list)-1].Attempts >= maxAttempts {
		return Token{}, account.ErrTokenNotFound
	}

	list[len(list)-1].Attempts++

	return list[len(list)-1], nil
}

func (c *codes) DeleteEmailTokens(_ context.Context, _ int64, kind string) error {
	if c.deleteErr != nil {
		return c.deleteErr
	}

	delete(c.tokens, kind)

	return nil
}

func (c *codes) SetEmailVerified(_ context.Context, userID int64) error {
	if c.verifyErr != nil {
		return c.verifyErr
	}

	c.verified[userID] = true

	return nil
}

// sender keeps what it sends; err fails every send.
type sender struct {
	mu   sync.Mutex
	sent []Message
	err  error
}

func (s *sender) Send(_ context.Context, _ string, m Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sent = append(s.sent, m)

	return s.err
}

func (s *sender) last() Message {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.sent[len(s.sent)-1]
}

// access knows the access token "alice" and "github"; anything else is refused.
type access struct{ users *users }

func (a access) Me(_ context.Context, accessToken, _ string) (account.User, error) {
	user, ok := a.users.byEmail[accessToken+"@example.com"]
	if !ok {
		return account.User{}, account.ErrInvalidToken
	}

	return user, nil
}

// ended counts the users whose sessions ended; err fails it.
type ended struct {
	users []int64
	err   error
}

func (e *ended) EndAll(_ context.Context, userID int64, _ string) error {
	e.users = append(e.users, userID)
	return e.err
}

type fixture struct {
	svc    *Service
	users  *users
	codes  *codes
	sender *sender
	ended  *ended
	now    time.Time
}

// newFixture is the service with alice (local, unconfirmed), bob (local, confirmed), github (OAuth)
// and dave (local, confirmed, blocked); emails are sent at once, the clock is the fixture's.
func newFixture(t *testing.T) *fixture {
	t.Helper()

	f := &fixture{
		users: &users{byEmail: map[string]account.User{
			"alice@example.com":  {ID: 1, Email: "alice@example.com", Provider: account.ProviderLocal},
			"bob@example.com":    {ID: 2, Email: "bob@example.com", Provider: account.ProviderLocal, EmailVerified: true},
			"github@example.com": {ID: 3, Email: "github@example.com", Provider: "github"},
			"dave@example.com":   {ID: 4, Email: "dave@example.com", Provider: account.ProviderLocal, EmailVerified: true, IsBlocked: true},
		}, passwords: map[int64]string{}},
		codes:  newCodes(),
		sender: &sender{},
		ended:  &ended{},
		now:    time.Now(),
	}
	f.svc = New(slog.New(slog.DiscardHandler), f.users, access{f.users}, f.ended).
		WithMail(f.codes, f.sender).
		WithClock(func() time.Time { return f.now }).
		WithBackground(func(send func()) { send() })

	return f
}

var digits = regexp.MustCompile(`\b\d{6,8}\b`)

// codeIn is the code a message carries.
func codeIn(t *testing.T, m Message) string {
	t.Helper()

	code := digits.FindString(m.Text)
	require.NotEmpty(t, code, m.Text)

	return code
}

// A new account gets a code; the code confirms it, once.
func TestVerification(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	f.svc.Registered(ctx, "alice@example.com")
	require.Len(t, f.sender.sent, 1)

	code := codeIn(t, f.sender.last())
	require.ErrorIs(t, f.svc.VerifyEmail(ctx, "alice", "s", "000000x"), ErrBadCode)
	require.NoError(t, f.svc.VerifyEmail(ctx, "alice", "s", code))
	assert.True(t, f.codes.verified[1])
	assert.Empty(t, f.codes.tokens[TokenVerify], "a used code is gone")
}

// A code is not sent again within a minute, nor more than 5 in an hour.
func TestSendVerification_Limits(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	require.NoError(t, f.svc.SendVerification(ctx, "alice", "s"))
	require.ErrorIs(t, f.svc.SendVerification(ctx, "alice", "s"), ErrTooSoon)

	for range 4 {
		f.now = f.now.Add(2 * time.Minute)
		require.NoError(t, f.svc.SendVerification(ctx, "alice", "s"))
	}

	f.now = f.now.Add(2 * time.Minute)
	require.ErrorIs(t, f.svc.SendVerification(ctx, "alice", "s"), ErrTooSoon, "the sixth in an hour")
}

// A confirmed account, or one without a password of its own, is not asked for a code.
func TestVerification_Confirmed(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	require.NoError(t, f.svc.SendVerification(ctx, "bob", "s"))
	require.NoError(t, f.svc.SendVerification(ctx, "github", "s"))
	require.NoError(t, f.svc.VerifyEmail(ctx, "bob", "s", "123456"))
	assert.Empty(t, f.sender.sent)
	assert.True(t, f.svc.Sends())

	require.ErrorIs(t, f.svc.SendVerification(ctx, "nobody", "s"), account.ErrInvalidToken)
	require.ErrorIs(t, f.svc.VerifyEmail(ctx, "nobody", "s", "123456"), account.ErrInvalidToken)
}

// A code works 15 minutes and 5 tries.
func TestVerifyEmail_ExpiresAndRunsOut(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	require.NoError(t, f.svc.SendVerification(ctx, "alice", "s"))
	code := codeIn(t, f.sender.last())

	f.now = f.now.Add(16 * time.Minute)
	require.ErrorIs(t, f.svc.VerifyEmail(ctx, "alice", "s", code), ErrBadCode)

	f.now = f.now.Add(time.Minute)
	require.NoError(t, f.svc.SendVerification(ctx, "alice", "s"))
	code = codeIn(t, f.sender.last())

	for range 5 {
		require.ErrorIs(t, f.svc.VerifyEmail(ctx, "alice", "s", "nope"), ErrBadCode)
	}

	require.ErrorIs(t, f.svc.VerifyEmail(ctx, "alice", "s", code), ErrBadCode, "the five tries were spent")
}

func TestVerification_StoreFailures(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	for name, tc := range map[string]struct {
		set  func(c *codes)
		send bool
	}{
		"last":   {func(c *codes) { c.lastErr = errStore }, true},
		"count":  {func(c *codes) { c.countErr = errStore }, true},
		"add":    {func(c *codes) { c.addErr = errStore }, true},
		"take":   {func(c *codes) { c.takeErr = errStore }, false},
		"verify": {func(c *codes) { c.verifyErr = errStore }, false},
	} {
		f := newFixture(t)

		if !tc.send {
			require.NoError(t, f.svc.SendVerification(ctx, "alice", "s"))
			code := codeIn(t, f.sender.last())
			tc.set(f.codes)
			require.ErrorIs(t, f.svc.VerifyEmail(ctx, "alice", "s", code), errStore, name)

			continue
		}

		tc.set(f.codes)
		require.ErrorIs(t, f.svc.SendVerification(ctx, "alice", "s"), errStore, name)
	}

	f := newFixture(t)
	f.sender.err = errStore
	f.svc.Registered(ctx, "alice@example.com")
	assert.Len(t, f.sender.sent, 1, "a code that did not go out is only logged")
}

// Without mail nothing is asked or sent, and a reset code never works.
func TestWithoutMail(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	svc := New(slog.New(slog.DiscardHandler), f.users, access{f.users}, f.ended)
	ctx := context.Background()

	assert.False(t, svc.Sends())
	svc.Registered(ctx, "alice@example.com")
	require.NoError(t, svc.SendVerification(ctx, "alice", "s"))
	require.NoError(t, svc.RequestPasswordReset(ctx, "bob@example.com"))
	require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "bob@example.com", "12345678", "new"), ErrBadCode)
	svc.PasswordChanged(ctx, f.users.byEmail["bob@example.com"])
}

// A confirmed local account gets a reset code; the code sets the password and ends the sessions.
func TestPasswordReset(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	require.NoError(t, f.svc.RequestPasswordReset(ctx, " Bob@Example.com "))
	require.Len(t, f.sender.sent, 1)
	code := codeIn(t, f.sender.last())

	require.ErrorIs(t, f.svc.ResetPasswordByCode(ctx, "bob@example.com", "00000000", "new"), ErrBadCode)
	require.NoError(t, f.svc.ResetPasswordByCode(ctx, "bob@example.com", code, "new"))
	require.NoError(t, account.ComparePassword([]byte(f.users.passwords[2]), "new"))
	assert.Equal(t, []int64{2}, f.ended.users)
	assert.Contains(t, f.sender.last().Text, "with a code from email", "the notice of the reset")
}

// A reset answers alike for any email, and sends nothing to an account that cannot take one; no
// more than 3 codes an hour.
func TestRequestPasswordReset_SendsOnlyWhereItMay(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	for _, email := range []string{"nobody@example.com", "alice@example.com", "github@example.com", "dave@example.com"} {
		require.NoError(t, f.svc.RequestPasswordReset(ctx, email), email)
	}

	assert.Empty(t, f.sender.sent)

	for range 4 {
		require.NoError(t, f.svc.RequestPasswordReset(ctx, "bob@example.com"))
	}

	assert.Len(t, f.sender.sent, 3, "the fourth in an hour")

	// When another replica fills the limit between CountEmailTokensSince and AddEmailTokenWithinLimit,
	// no email is sent.
	f.codes.limitFull = true
	f.codes.tokens[TokenReset] = nil
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "bob@example.com"))
	assert.Len(t, f.sender.sent, 3)

	f.codes.addErr = errStore
	f.codes.tokens = map[string][]Token{}
	require.NoError(t, f.svc.RequestPasswordReset(ctx, "bob@example.com"), "a code that is not kept is only logged")

	f.users.err = errStore
	require.ErrorIs(t, f.svc.RequestPasswordReset(ctx, "bob@example.com"), errStore)
}

func TestResetPasswordByCode_Refusals(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	f := newFixture(t)
	require.ErrorIs(t, f.svc.ResetPasswordByCode(ctx, "nobody@example.com", "1", "new"), ErrBadCode)
	require.ErrorIs(t, f.svc.ResetPasswordByCode(ctx, "github@example.com", "1", "new"), ErrBadCode)

	// A blocked account's code is spent and refused.
	f.codes.tokens[TokenReset] = []Token{codeFor(t, "12345678", f.now)}
	require.ErrorIs(t, f.svc.ResetPasswordByCode(ctx, "dave@example.com", "12345678", "new"), account.ErrUserBlocked)

	for name, set := range map[string]func(f *fixture){
		"update": func(f *fixture) { f.users.updateErr = errStore },
		"delete": func(f *fixture) { f.codes.deleteErr = errStore },
		"end":    func(f *fixture) { f.ended.err = errStore },
		"hash":   nil,
	} {
		g := newFixture(t)
		g.codes.tokens[TokenReset] = []Token{codeFor(t, "12345678", g.now)}

		if set == nil {
			require.Error(t, g.svc.ResetPasswordByCode(ctx, "bob@example.com", "12345678", string(make([]byte, 73))), name)
			continue
		}

		set(g)
		require.ErrorIs(t, g.svc.ResetPasswordByCode(ctx, "bob@example.com", "12345678", "new"), errStore, name)
	}

	f = newFixture(t)
	f.users.err = errStore
	require.ErrorIs(t, f.svc.ResetPasswordByCode(ctx, "bob@example.com", "1", "new"), errStore)
}

func codeFor(t *testing.T, code string, now time.Time) Token {
	t.Helper()

	hash, err := account.HashPassword(code)
	require.NoError(t, err)

	return Token{Hash: []byte(hash), ExpiresAt: now.Add(time.Minute)}
}

// The notices go to accounts with a password of their own only; an unknown event sends nothing.
func TestNotices(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := context.Background()

	f.svc.PasswordChanged(ctx, f.users.byEmail["bob@example.com"])
	f.svc.PasswordChanged(ctx, f.users.byEmail["github@example.com"])
	require.NoError(t, f.svc.Notify(ctx, 2, EventRecoveryMade, ""))
	require.NoError(t, f.svc.Notify(ctx, 2, EventDeviceAdded, "Firefox on Linux"))
	require.NoError(t, f.svc.Notify(ctx, 2, "something else", ""))
	require.Len(t, f.sender.sent, 3)
	assert.Contains(t, f.sender.last().Text, "Firefox on Linux")

	require.ErrorIs(t, f.svc.Notify(ctx, 99, EventDeviceAdded, ""), account.ErrUserNotFound)

	f.sender.err = errStore
	f.svc.PasswordChanged(ctx, f.users.byEmail["bob@example.com"])
	assert.Len(t, f.sender.sent, 4, "a notice that did not go out is only logged")
}

// Without WithBackground a notice goes out after the call, on its own goroutine.
func TestNotices_InTheBackground(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	svc := New(slog.New(slog.DiscardHandler), f.users, access{f.users}, f.ended).WithMail(f.codes, f.sender)

	svc.PasswordChanged(context.Background(), f.users.byEmail["bob@example.com"])

	assert.Eventually(t, func() bool {
		f.sender.mu.Lock()
		defer f.sender.mu.Unlock()

		return len(f.sender.sent) == 1
	}, time.Second, time.Millisecond)
}
