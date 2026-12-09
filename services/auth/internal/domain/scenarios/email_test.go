package scenarios_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTokens keeps the emailed tokens in memory and confirms emails in the fake users.
type fakeTokens struct {
	mu     sync.Mutex
	users  *fakeUsers
	tokens map[string][]mailing.Token // by kind
	now    func() time.Time
}

func newFakeTokens(users *fakeUsers, now func() time.Time) *fakeTokens {
	return &fakeTokens{users: users, tokens: map[string][]mailing.Token{}, now: now}
}

func (f *fakeTokens) AddEmailToken(_ context.Context, userID int64, kind string, hash []byte, expiresAt time.Time) error {
	f.tokens[kind] = append(f.tokens[kind], mailing.Token{UserID: userID, Hash: hash, CreatedAt: f.now(), ExpiresAt: expiresAt})
	return nil
}

func (f *fakeTokens) last(userID int64, kind string) int {
	for i, v := range slices.Backward(f.tokens[kind]) {
		if v.UserID == userID {
			return i
		}
	}

	return -1
}

func (f *fakeTokens) LastEmailToken(_ context.Context, userID int64, kind string) (mailing.Token, error) {
	if i := f.last(userID, kind); i >= 0 {
		return f.tokens[kind][i], nil
	}

	return mailing.Token{}, account.ErrTokenNotFound
}

func (f *fakeTokens) CountEmailTokensSince(_ context.Context, userID int64, kind string, since time.Time) (int, error) {
	n := 0

	for _, t := range f.tokens[kind] {
		if t.UserID == userID && !t.CreatedAt.Before(since) {
			n++
		}
	}

	return n, nil
}

func (f *fakeTokens) AddEmailTokenWithinLimit(ctx context.Context, userID int64, kind string, hash []byte, expiresAt, since time.Time, limit int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	n := 0

	for _, t := range f.tokens[kind] {
		if t.UserID == userID && !t.CreatedAt.Before(since) {
			n++
		}
	}

	if n >= limit {
		return false, nil
	}

	f.tokens[kind] = append(f.tokens[kind], mailing.Token{UserID: userID, Hash: hash, CreatedAt: f.now(), ExpiresAt: expiresAt})

	return true, nil
}

func (f *fakeTokens) TakeEmailTokenAttempt(_ context.Context, userID int64, kind string, maxAttempts int) (mailing.Token, error) {
	i := f.last(userID, kind)
	if i < 0 || f.tokens[kind][i].Attempts >= maxAttempts {
		return mailing.Token{}, account.ErrTokenNotFound
	}

	f.tokens[kind][i].Attempts++

	return f.tokens[kind][i], nil
}

func (f *fakeTokens) DeleteEmailTokens(_ context.Context, userID int64, kind string) error {
	kept := f.tokens[kind][:0]

	for _, t := range f.tokens[kind] {
		if t.UserID != userID {
			kept = append(kept, t)
		}
	}

	f.tokens[kind] = kept

	return nil
}

func (f *fakeTokens) SetEmailVerified(_ context.Context, userID int64) error {
	//nolint:gocritic // rangeValCopy: map values are not addressable
	for email, u := range f.users.users {
		if u.ID == userID {
			u.EmailVerified = true
			f.users.users[email] = u
		}
	}

	return nil
}

// fakeMail keeps the emails sent; fail makes sending fail.
type fakeMail struct {
	sent []sentMail
	fail bool
}

type sentMail struct{ to, subject, text string }

func (f *fakeMail) Send(_ context.Context, to string, m mailing.Message) error {
	if f.fail {
		return errors.New("resend is down")
	}

	f.sent = append(f.sent, sentMail{to, m.Subject, m.Text})

	return nil
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// clock is a time the test moves.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// mailService is the service with mail, Bob registered unconfirmed (ID 2) and Bob's session.
func mailService(t *testing.T) (*AuthService, *fakeUsers, *fakeSessions, *fakeMail, *clock) {
	t.Helper()

	svc, users, sessions := newService(t)
	users.users["alice@example.com"] = func(u account.User) account.User { u.EmailVerified = true; return u }(users.users["alice@example.com"])
	c := &clock{t: time.Now()}
	outbox := &fakeMail{}
	// The reset code and the notices are sent in the background; here at once, so the tests see them.
	svc.WithMail(newFakeTokens(users, c.now), outbox).WithClock(c.now).WithBackground(func(send func()) { send() })

	return svc, users, sessions, outbox, c
}

func registerBob(t *testing.T, svc *AuthService, users *fakeUsers, sessions *fakeSessions) string {
	t.Helper()

	users.users["bob@example.com"] = account.User{ID: 2, Email: "bob@example.com", Username: "bob", Provider: "local"}

	require.NoError(t, svc.Register(context.Background(), "bob@example.com", "bob", "pass-value", ""))
	activeSession(sessions, "bob-session", 2)

	return sessionToken(t, 2, "bob-session")
}

func TestRegisterSendsCode(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, sessions, outbox, _ := mailService(t)

	token := registerBob(t, svc, users, sessions)

	require.Len(t, outbox.sent, 1)
	assert.Equal(t, "bob@example.com", outbox.sent[0].to)
	assert.Regexp(t, sixDigits, outbox.sent[0].text)

	_, err := svc.VerifyAccess(ctx, token, "bob-session")
	require.ErrorIs(t, err, ErrEmailNotVerified)

	me, err := svc.Me(ctx, token, "bob-session")
	require.NoError(t, err)
	assert.False(t, me.EmailVerified)
}

func TestVerifyEmail(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, sessions, outbox, _ := mailService(t)
	token := registerBob(t, svc, users, sessions)
	code := sixDigits.FindString(outbox.sent[0].text)

	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}

	require.ErrorIs(t, svc.VerifyEmail(ctx, token, "bob-session", wrong), ErrBadCode)
	require.NoError(t, svc.VerifyEmail(ctx, token, "bob-session", code))

	_, err := svc.VerifyAccess(ctx, token, "bob-session")
	require.NoError(t, err)
}

func TestCodeBurnsAfterFiveTries(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, sessions, outbox, _ := mailService(t)
	token := registerBob(t, svc, users, sessions)
	code := sixDigits.FindString(outbox.sent[0].text)

	for range 5 {
		require.ErrorIs(t, svc.VerifyEmail(ctx, token, "bob-session", "x"+code[1:]), ErrBadCode)
	}

	require.ErrorIs(t, svc.VerifyEmail(ctx, token, "bob-session", code), ErrBadCode)
}

func TestCodeExpires(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, sessions, outbox, c := mailService(t)
	token := registerBob(t, svc, users, sessions)
	code := sixDigits.FindString(outbox.sent[0].text)

	c.t = c.t.Add(16 * time.Minute)

	require.ErrorIs(t, svc.VerifyEmail(ctx, token, "bob-session", code), ErrBadCode)
}

func TestResendLimits(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, sessions, outbox, c := mailService(t)
	token := registerBob(t, svc, users, sessions)

	require.ErrorIs(t, svc.SendVerification(ctx, token, "bob-session"), ErrTooSoon)

	for range 4 {
		c.t = c.t.Add(61 * time.Second)
		require.NoError(t, svc.SendVerification(ctx, token, "bob-session"))
	}

	c.t = c.t.Add(61 * time.Second)
	require.ErrorIs(t, svc.SendVerification(ctx, token, "bob-session"), ErrTooSoon, "six in an hour")
	assert.Len(t, outbox.sent, 5)

	// The newest code is the one that works.
	require.NoError(t, svc.VerifyEmail(ctx, token, "bob-session", sixDigits.FindString(outbox.sent[4].text)))
}

func TestRegisterSurvivesMailFailure(t *testing.T) {
	t.Parallel()
	svc, users, sessions, outbox, _ := mailService(t)
	outbox.fail = true

	registerBob(t, svc, users, sessions)

	assert.Empty(t, outbox.sent)
}

func TestOAuthUserIsVerified(t *testing.T) {
	t.Parallel()
	svc, users, sessions, _, _ := mailService(t)
	users.users["carol@example.com"] = account.User{ID: 3, Email: "carol@example.com", Provider: "github"}

	activeSession(sessions, "carol-session", 3)

	_, err := svc.VerifyAccess(context.Background(), sessionToken(t, 3, "carol-session"), "carol-session")
	require.NoError(t, err)
}

var eightDigits = regexp.MustCompile(`\b\d{8}\b`)

// resetCode is the code of the newest reset email sent.
func resetCode(t *testing.T, sent *fakeMail) string {
	t.Helper()

	for _, m := range slices.Backward(sent.sent) {
		if code := eightDigits.FindString(m.text); code != "" {
			return code
		}
	}

	t.Fatal("no reset code was sent")

	return ""
}

func TestResetCode(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, sessions, sent, _ := mailService(t)
	activeSession(sessions, "alice-session", 1)

	require.NoError(t, svc.RequestPasswordReset(ctx, "Alice@Example.com"))
	require.Len(t, sent.sent, 1)
	assert.Equal(t, "alice@example.com", sent.sent[0].to)
	assert.Contains(t, sent.sent[0].text, "recovery file", "the email says what the reset does not open")

	require.NoError(t, svc.ResetPasswordByCode(ctx, "alice@example.com", resetCode(t, sent), "new-password"))

	_, _, err := svc.Login(ctx, "alice@example.com", "right-password", 1, "", "")
	require.ErrorIs(t, err, ErrInvalidCredentials)
	_, _, err = svc.Login(ctx, "alice@example.com", "new-password", 1, "", "")
	require.NoError(t, err)
	assert.Contains(t, sessions.revoked, "alice-session", "the reset ends the sessions")
	assert.Equal(t, "Your PixelCloud password was reset", sent.sent[len(sent.sent)-1].subject, "a notice follows")
}

func TestResetCodeOnce(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, _, sent, _ := mailService(t)

	require.NoError(t, svc.RequestPasswordReset(ctx, "alice@example.com"))
	first := resetCode(t, sent)
	require.NoError(t, svc.RequestPasswordReset(ctx, "alice@example.com"))
	second := resetCode(t, sent)

	if first != second {
		require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "alice@example.com", first, "new-password"), ErrBadCode, "a newer code replaces it")
	}

	require.NoError(t, svc.ResetPasswordByCode(ctx, "alice@example.com", second, "new-password"))
	require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "alice@example.com", second, "newer-password"), ErrBadCode, "once")
}

func TestResetCodeBurnsAfterFiveTries(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, _, sent, _ := mailService(t)

	require.NoError(t, svc.RequestPasswordReset(ctx, "alice@example.com"))
	code := resetCode(t, sent)

	wrong := "00000000"
	if code == wrong {
		wrong = "11111111"
	}

	for range 5 {
		require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "alice@example.com", wrong, "new-password"), ErrBadCode)
	}

	require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "alice@example.com", code, "new-password"), ErrBadCode, "the right code after five wrong ones")
}

func TestResetCodeOfAnotherAccount(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, _, sent, _ := mailService(t)
	users.users["bob@example.com"] = account.User{ID: 2, Email: "bob@example.com", Provider: "local", EmailVerified: true}

	require.NoError(t, svc.RequestPasswordReset(ctx, "alice@example.com"))

	require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "bob@example.com", resetCode(t, sent), "new-password"), ErrBadCode)
	require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "nobody@example.com", resetCode(t, sent), "new-password"), ErrBadCode)
}

func TestResetCodeExpires(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, _, sent, c := mailService(t)

	require.NoError(t, svc.RequestPasswordReset(ctx, "alice@example.com"))
	c.t = c.t.Add(16 * time.Minute)

	require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "alice@example.com", resetCode(t, sent), "new-password"), ErrBadCode)
}

// A change of the password and the hub's changes to the keys are emailed as notices.
func TestNotices(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, sessions, sent, _ := mailService(t)
	activeSession(sessions, "alice-session", 1)

	require.NoError(t, svc.ChangePassword(ctx, sessionToken(t, 1, "alice-session"), "alice-session", "right-password", "new-password"))
	require.NoError(t, svc.ResetPasswordByRecovery(ctx, 1, "reset-password"))
	require.NoError(t, svc.NotifyAccount(ctx, 1, EventRecoveryMade, ""))
	require.NoError(t, svc.NotifyAccount(ctx, 1, EventDeviceAdded, "Firefox"))

	subjects := make([]string, 0, len(sent.sent))
	for _, m := range sent.sent {
		assert.Equal(t, "alice@example.com", m.to)
		subjects = append(subjects, m.subject)
	}

	assert.Equal(t, []string{
		"Your PixelCloud password was changed", "Your PixelCloud password was reset",
		"A new PixelCloud recovery file was made", "A new device opens your PixelCloud saves",
	}, subjects)
	assert.Contains(t, sent.sent[1].text, "recovery file")
	assert.Contains(t, sent.sent[3].text, "Firefox")

	ok, err := svc.CheckPassword(ctx, 1, "reset-password")
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = svc.CheckPassword(ctx, 1, "new-password")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestResetRequestQuiet(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, _, outbox, _ := mailService(t)
	users.users["steam@example.com"] = account.User{ID: 4, Email: "steam@example.com", Provider: "steam", EmailVerified: true}
	users.users["bob@example.com"] = account.User{ID: 2, Email: "bob@example.com", Provider: "local"}

	require.NoError(t, svc.RequestPasswordReset(ctx, "nobody@example.com"))
	require.NoError(t, svc.RequestPasswordReset(ctx, "steam@example.com"))
	require.NoError(t, svc.RequestPasswordReset(ctx, "bob@example.com"))

	assert.Empty(t, outbox.sent)
}

func TestResetRequestLimit(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _, _, outbox, _ := mailService(t)

	for range 4 {
		require.NoError(t, svc.RequestPasswordReset(ctx, "alice@example.com"))
	}

	assert.Len(t, outbox.sent, 3)
}

func TestResetBlockedUser(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, users, _, outbox, _ := mailService(t)

	require.NoError(t, svc.RequestPasswordReset(ctx, "alice@example.com"))

	alice := users.users["alice@example.com"]
	alice.IsBlocked = true
	users.users["alice@example.com"] = alice

	require.ErrorIs(t, svc.ResetPasswordByCode(ctx, "alice@example.com", resetCode(t, outbox), "new-password"), ErrUserBlocked)
}

// slowMail holds every email until released.
type slowMail struct{ release chan struct{} }

func (m slowMail) Send(context.Context, string, mailing.Message) error {
	<-m.release
	return nil
}

// The request answers without waiting for the email: how long it takes must not tell whether the
// account exists.
func TestResetRequestDoesNotWaitForTheEmail(t *testing.T) {
	t.Parallel()

	svc, users, _ := newService(t)
	alice := users.users["alice@example.com"]
	alice.EmailVerified = true
	users.users["alice@example.com"] = alice

	outbox := slowMail{release: make(chan struct{})}

	t.Cleanup(func() { close(outbox.release) })
	svc.WithMail(newFakeTokens(users, time.Now), outbox)

	done := make(chan error, 1)
	go func() { done <- svc.RequestPasswordReset(context.Background(), "alice@example.com") }()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("the request waited for the email")
	}
}
