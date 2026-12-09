package scenarios_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const appSecret = "app-secret"

// testApp is the app row as the database returns it: without a secret.
var testApp = account.App{ID: 1, Name: "test", Address: "127.0.0.1:3000"}

type fakeUsers struct {
	users   map[string]account.User
	blocked []int64
}

func (f *fakeUsers) Register(context.Context, string, string, string, string, string) error {
	return nil
}

func (f *fakeUsers) UserByEmail(_ context.Context, email string) (account.User, error) {
	u, ok := f.users[email]
	if !ok {
		return account.User{}, account.ErrUserNotFound
	}

	return u, nil
}

func (f *fakeUsers) UserByID(_ context.Context, id int64) (account.User, error) {
	//nolint:gocritic // rangeValCopy: map values are not addressable
	for _, u := range f.users {
		if u.ID == id {
			return u, nil
		}
	}

	return account.User{}, account.ErrUserNotFound
}

func (f *fakeUsers) Update(_ context.Context, id int64, _, _, passHash, _ *string, isBlocked *bool) error {
	if isBlocked != nil && *isBlocked {
		f.blocked = append(f.blocked, id)
	}

	if passHash != nil {
		//nolint:gocritic // rangeValCopy: map values are not addressable
		for email, u := range f.users {
			if u.ID == id {
				u.PassHash, u.PasswordDerived = []byte(*passHash), true
				f.users[email] = u
			}
		}
	}

	return nil
}

type fakeApps struct{}

func (fakeApps) App(_ context.Context, id int32) (account.App, error) {
	if id != testApp.ID {
		return account.App{}, account.ErrAppNotFound
	}

	return testApp, nil
}

type fakeSessions struct {
	sessions map[string]account.Session
	revoked  []string
	touched  []string
	oauth    map[string]account.OAuthSession
	tv       map[string]tvlogin.Ticket
	tvCode   map[string]string
	// prevRefresh is each session's refresh hash just replaced; noGrace makes it answer as reused.
	prevRefresh map[string]string
	noGrace     bool
}

func newFakeSessions() *fakeSessions { return &fakeSessions{sessions: map[string]account.Session{}} }

func (f *fakeSessions) Create(_ context.Context, key account.SessionKey, appName, device, country, refreshHash, refreshSecret string, _ time.Time) error {
	now := time.Now()
	f.sessions[key.SessionID] = account.Session{
		ID: key.SessionID, UserID: key.UserID, AppID: key.AppID, AppName: appName, Device: device, Country: country,
		RefreshToken: refreshHash, RefreshSecret: refreshSecret, CreatedAt: now, UpdatedAt: &now,
	}

	return nil
}

func (f *fakeSessions) GetByID(_ context.Context, key account.SessionKey) (account.Session, error) {
	s, ok := f.sessions[key.SessionID]
	if !ok || s.UserID != key.UserID || s.AppID != key.AppID {
		return account.Session{}, account.ErrSessionNotFound
	}

	return s, nil
}

func (f *fakeSessions) GetBySessionID(_ context.Context, id string) (account.Session, error) {
	s, ok := f.sessions[id]
	if !ok {
		return account.Session{}, account.ErrSessionNotFound
	}

	return s, nil
}

func (f *fakeSessions) GetByParam(_ context.Context, key account.SessionKey) ([]account.Session, error) {
	var out []account.Session

	//nolint:gocritic // rangeValCopy: map values are not addressable
	for _, s := range f.sessions {
		if s.UserID == key.UserID {
			out = append(out, s)
		}
	}

	return out, nil
}

func (f *fakeSessions) Revoke(_ context.Context, id string) error {
	f.revoked = append(f.revoked, id)
	return nil
}

// RotateRefresh is the Redis script's: the record's hash is the current one, and the one replaced
// answers within grace (the fake has no clock: always).
func (f *fakeSessions) RotateRefresh(_ context.Context, session account.Session, presented, next string, _, _ time.Duration) (account.RefreshRotation, error) {
	if f.prevRefresh == nil {
		f.prevRefresh = map[string]string{}
	}

	current := f.sessions[session.ID]
	if current.RefreshToken == presented {
		f.prevRefresh[session.ID] = presented
		current.RefreshToken = next
		f.sessions[session.ID] = current

		return account.RefreshRotated, nil
	}

	if f.prevRefresh[session.ID] == presented && !f.noGrace {
		return account.RefreshGrace, nil
	}

	return account.RefreshReused, nil
}

func (f *fakeSessions) Touch(_ context.Context, id string) error {
	f.touched = append(f.touched, id)
	return nil
}

func (f *fakeSessions) NameDevice(_ context.Context, id, device string) error {
	s, ok := f.sessions[id]
	if !ok {
		return account.ErrSessionNotFound
	}

	if s.Status != 0 || device == "" || s.Device == device {
		return nil
	}

	s.Device = device
	f.sessions[id] = s

	return nil
}

// SaveOAuthSession keeps the OAuth states; GetOAuthSession takes one, as Redis does.
func (f *fakeSessions) SaveOAuthSession(_ context.Context, appID int32, provider, session, state string) error {
	if f.oauth == nil {
		f.oauth = map[string]account.OAuthSession{}
	}

	f.oauth[provider+":"+state] = account.OAuthSession{Session: session, AppID: appID}

	return nil
}

func (f *fakeSessions) GetOAuthSession(_ context.Context, provider, state string) (account.OAuthSession, error) {
	got, ok := f.oauth[provider+":"+state]
	if !ok {
		return account.OAuthSession{}, account.ErrSessionNotFound
	}

	delete(f.oauth, provider+":"+state)

	return got, nil
}

func (f *fakeSessions) SaveTvLogin(_ context.Context, ticket tvlogin.Ticket) error {
	if f.tv == nil {
		f.tv = map[string]tvlogin.Ticket{}
		f.tvCode = map[string]string{}
	}

	if prev, ok := f.tvCode[ticket.UserCode]; ok && prev != ticket.DeviceCode {
		return account.ErrSessionNotFound
	}

	f.tv[ticket.DeviceCode] = ticket
	f.tvCode[ticket.UserCode] = ticket.DeviceCode

	return nil
}

func (f *fakeSessions) TvLogin(_ context.Context, deviceCode string) (tvlogin.Ticket, error) {
	ticket, ok := f.tv[deviceCode]
	if !ok || time.Now().After(ticket.ExpiresAt) {
		return tvlogin.Ticket{}, account.ErrSessionNotFound
	}

	return ticket, nil
}

func (f *fakeSessions) TvLoginByUserCode(ctx context.Context, userCode string) (tvlogin.Ticket, error) {
	deviceCode, ok := f.tvCode[userCode]
	if !ok {
		return tvlogin.Ticket{}, account.ErrSessionNotFound
	}

	return f.TvLogin(ctx, deviceCode)
}

func newService(t *testing.T) (*AuthService, *fakeUsers, *fakeSessions) {
	t.Helper()

	hash, err := account.HashPassword("right-password")
	require.NoError(t, err)

	users := &fakeUsers{users: map[string]account.User{
		"alice@example.com": {ID: 1, Email: "alice@example.com", Username: "alice", PassHash: []byte(hash), Provider: "local"},
	}}
	sessions := newFakeSessions()
	log := slog.New(slog.DiscardHandler)

	return New(log, users, fakeApps{}, map[int32]string{testApp.ID: appSecret}, sessions, time.Minute, time.Hour), users, sessions
}

func accessToken(t *testing.T, uid int64) string {
	t.Helper()
	return sessionToken(t, uid, "")
}

// sessionToken is an access token minted for the server session sid.
func sessionToken(t *testing.T, uid int64, sid string) string {
	t.Helper()

	signed, _, err := token.CreateAccessToken(uid, testApp.ID, sid, "x@example.com", 0, time.Minute, appSecret)
	require.NoError(t, err)

	return signed
}

func TestRevokeSession_RejectsForeignSession(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	sessions.sessions["bob-session"] = account.Session{ID: "bob-session", UserID: 2, AppID: 1}

	err := svc.RevokeSession(context.Background(), accessToken(t, 1), testApp.ID, "bob-session")

	require.ErrorIs(t, err, ErrSessionNotFound, "got %v", err)
	assert.Empty(t, sessions.revoked)
}

func TestRevokeSession_RevokesOwnSession(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	sessions.sessions["alice-session"] = account.Session{ID: "alice-session", UserID: 1, AppID: 1}

	require.NoError(t, svc.RevokeSession(context.Background(), accessToken(t, 1), testApp.ID, "alice-session"))

	assert.Equal(t, []string{"alice-session"}, sessions.revoked)
}

func TestSessions_SessionWithoutUpdatedAtUsesCreatedAt(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	sessions.sessions["old"] = account.Session{ID: "old", UserID: 1, AppID: 1, CreatedAt: created}

	list, err := svc.Sessions(context.Background(), accessToken(t, 1), testApp.ID)

	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, created, list[0].LastActivity)
}

func TestRefreshToken_TouchesSession(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	_, resp, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "203.0.113.4", "agent")
	require.NoError(t, err)

	_, err = svc.RefreshToken(context.Background(), resp.RefreshToken, "203.0.113.4", "agent")

	require.NoError(t, err)
	assert.Equal(t, []string{resp.SessionID}, sessions.touched)
}

func TestRefreshToken_NamesUnknownDeviceFromTheClient(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	_, resp, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "203.0.113.4", "okhttp/4.12.0")
	require.NoError(t, err)
	require.Equal(t, "Unknown device", sessions.sessions[resp.SessionID].Device)

	_, err = svc.RefreshToken(context.Background(), resp.RefreshToken, "203.0.113.4", "PixelCloudTV/1.0 (Android TV)")

	require.NoError(t, err)
	assert.Equal(t, "PixelCloud TV app", sessions.sessions[resp.SessionID].Device)
}

func TestRefreshToken_KeepsAKnownDevice(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	ua := "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"
	_, resp, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "203.0.113.4", ua)
	require.NoError(t, err)

	_, err = svc.RefreshToken(context.Background(), resp.RefreshToken, "203.0.113.4", "PixelCloudTV/1.0 (Android TV)")

	require.NoError(t, err)
	assert.Equal(t, "Chrome on Linux", sessions.sessions[resp.SessionID].Device)
}

func TestLogin_UnknownAppIsAppNotFound(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService(t)

	_, _, err := svc.Login(context.Background(), "alice@example.com", "right-password", 99, "203.0.113.4", "agent")

	assert.ErrorIs(t, err, ErrAppNotFound, "got %v", err)
}

// An app the database knows but the config gives no secret signs nothing: an empty key would
// let anyone mint its tokens.
func TestLogin_AppWithoutConfiguredSecretIsAppNotFound(t *testing.T) {
	t.Parallel()
	_, users, sessions := newService(t)
	log := slog.New(slog.DiscardHandler)
	svc := New(log, users, fakeApps{}, map[int32]string{}, sessions, time.Minute, time.Hour)

	_, _, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "203.0.113.4", "agent")

	assert.ErrorIs(t, err, ErrAppNotFound, "got %v", err)
}

func TestBlockUser_UserWithoutSessionsIsBlocked(t *testing.T) {
	t.Parallel()
	svc, users, sessions := newService(t)
	admin := adminToken(t, users, sessions)

	require.NoError(t, svc.BlockUser(context.Background(), testApp.ID, admin, "alice@example.com"))

	assert.Equal(t, []int64{1}, users.blocked)
}

// adminToken is the access token of a live session of the ADMIN with id 9.
func adminToken(t *testing.T, users *fakeUsers, sessions *fakeSessions) string {
	t.Helper()

	users.users["admin@example.com"] = account.User{ID: 9, Email: "admin@example.com", Username: "admin", Role: 1}

	activeSession(sessions, "admin-session", 9)

	signed, _, err := token.CreateAccessToken(9, testApp.ID, "admin-session", "admin@example.com", 1, time.Minute, appSecret)
	require.NoError(t, err)

	return signed
}

func activeSession(s *fakeSessions, id string, uid int64) {
	now := time.Now()
	s.sessions[id] = account.Session{ID: id, UserID: uid, AppID: testApp.ID, CreatedAt: now, UpdatedAt: &now}
}

func TestVerifyAccess_ReturnsTheUser(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	activeSession(sessions, "alice-session", 1)

	user, err := svc.VerifyAccess(context.Background(), sessionToken(t, 1, "alice-session"), "alice-session")

	require.NoError(t, err)
	assert.Equal(t, int64(1), user.ID)
	assert.Equal(t, "alice", user.Username)
}

func TestVerifyAccess_RejectsTokenOfAnotherSecret(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	activeSession(sessions, "alice-session", 1)

	forged, _, err := token.CreateAccessToken(1, testApp.ID, "alice-session", "x@example.com", 0, time.Minute, "not-the-app-secret")
	require.NoError(t, err)

	_, err = svc.VerifyAccess(context.Background(), forged, "alice-session")

	assert.ErrorIs(t, err, ErrInvalidToken, "got %v", err)
}

func TestVerifyAccess_RejectsBlockedUser(t *testing.T) {
	t.Parallel()
	svc, users, sessions := newService(t)
	u := users.users["alice@example.com"]
	u.IsBlocked = true
	users.users["alice@example.com"] = u

	activeSession(sessions, "alice-session", 1)

	_, err := svc.VerifyAccess(context.Background(), sessionToken(t, 1, "alice-session"), "alice-session")

	assert.ErrorIs(t, err, ErrUserBlocked, "got %v", err)
}

func TestVerifyAccess_RejectsRevokedSession(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	activeSession(sessions, "alice-session", 1)
	s := sessions.sessions["alice-session"]
	s.Status = 2
	sessions.sessions["alice-session"] = s

	_, err := svc.VerifyAccess(context.Background(), sessionToken(t, 1, "alice-session"), "alice-session")

	assert.ErrorIs(t, err, ErrSessionRevoked, "got %v", err)
}

func TestVerifyAccess_RejectsSessionOfAnotherUser(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	activeSession(sessions, "bob-session", 2)

	_, err := svc.VerifyAccess(context.Background(), sessionToken(t, 1, "bob-session"), "bob-session")

	assert.ErrorIs(t, err, ErrSessionRevoked, "got %v", err)
}

func TestVerifyAccess_RejectsUnknownSession(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService(t)

	_, err := svc.VerifyAccess(context.Background(), sessionToken(t, 1, "missing"), "missing")

	assert.ErrorIs(t, err, ErrSessionRevoked, "got %v", err)
}

// The access token of a revoked session must not pass with another live session of the
// same user: the token is bound to the session it was issued for.
func TestVerifyAccess_RejectsTokenOfAnotherSession(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	activeSession(sessions, "alice-laptop", 1)
	activeSession(sessions, "alice-phone", 1)

	_, err := svc.VerifyAccess(context.Background(), sessionToken(t, 1, "alice-laptop"), "alice-phone")

	assert.ErrorIs(t, err, ErrSessionRevoked, "got %v", err)
}

func TestLogin_AccessTokenNamesItsSession(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService(t)

	_, resp, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "203.0.113.4", "agent")
	require.NoError(t, err)

	claims, err := token.VerifyAccessToken(resp.AccessToken, appSecret)
	require.NoError(t, err)
	assert.Equal(t, resp.SessionID, claims.SID)
}

type fixedPlace struct{}

func (fixedPlace) Place(string) (string, string) { return "Exampleville", "Exampleland" }

// A session keeps the device and the country it was opened from, not the address, the user
// agent or the city.
func TestLogin_SessionKeepsDeviceAndCountryOnly(t *testing.T) {
	t.Parallel()
	svc, _, sessions := newService(t)
	svc.WithCities(fixedPlace{})

	ua := "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

	_, resp, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "203.0.113.7", ua)
	require.NoError(t, err)

	stored := sessions.sessions[resp.SessionID]
	assert.Equal(t, "Chrome on Linux", stored.Device)
	assert.Equal(t, "Exampleland", stored.Country)
	data, err := json.Marshal(stored)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "203.0.113.7")
	assert.NotContains(t, string(data), "Mozilla")
	assert.NotContains(t, string(data), "Exampleville")
}

// The hub learns while a player plays that their login was revoked or they were blocked.
func TestSessionAlive(t *testing.T) {
	t.Parallel()
	svc, users, sessions := newService(t)
	ctx := context.Background()

	activeSession(sessions, "alice-session", 1)

	alive, err := svc.SessionAlive(ctx, 1, "alice-session")
	require.NoError(t, err)
	assert.True(t, alive)

	for name, check := range map[string]func() (bool, error){
		"another user's session": func() (bool, error) { return svc.SessionAlive(ctx, 9, "alice-session") },
		"an unknown session":     func() (bool, error) { return svc.SessionAlive(ctx, 1, "nope") },
	} {
		otherAlive, checkErr := check()
		require.NoError(t, checkErr, name)
		assert.False(t, otherAlive, name)
	}

	revoked := sessions.sessions["alice-session"]
	revoked.Status = 2
	sessions.sessions["alice-session"] = revoked
	alive, err = svc.SessionAlive(ctx, 1, "alice-session")
	require.NoError(t, err)
	assert.False(t, alive, "a revoked session")

	activeSession(sessions, "alice-session", 1)

	alice := users.users["alice@example.com"]
	alice.IsBlocked = true
	users.users["alice@example.com"] = alice
	alive, err = svc.SessionAlive(ctx, 1, "alice-session")
	require.NoError(t, err)
	assert.False(t, alive, "a blocked user")
}
