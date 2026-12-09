package sessions

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
)

const (
	appID     int32 = 1
	appSecret       = "app-secret"
)

var errStore = errors.New("store is down")

// users is the accounts by id; err fails every read.
type users struct {
	byID map[int64]account.User
	err  error
}

func (u *users) UserByID(_ context.Context, id int64) (account.User, error) {
	if u.err != nil {
		return account.User{}, u.err
	}

	user, ok := u.byID[id]
	if !ok {
		return account.User{}, account.ErrUserNotFound
	}

	return user, nil
}

// apps knows the app of appID and 2; err fails every read; reads counts them.
type apps struct {
	err   error
	reads int
}

func (a *apps) App(_ context.Context, id int32) (account.App, error) {
	a.reads++

	if a.err != nil {
		return account.App{}, a.err
	}

	if id != appID && id != 2 {
		return account.App{}, account.ErrAppNotFound
	}

	return account.App{ID: id, Name: "site", Address: "https://site.example"}, nil
}

// store keeps the sessions in memory; each err field fails its call.
type store struct {
	sessions map[string]account.Session
	hashes   map[string]string
	rotation account.RefreshRotation

	createErr, getErr, listErr, revokeErr, rotateErr, touchErr, nameErr error
}

func newStore() *store {
	return &store{sessions: map[string]account.Session{}, hashes: map[string]string{}, rotation: account.RefreshRotated}
}

func (s *store) Create(_ context.Context, key account.SessionKey, appName, device, country, refreshHash, refreshSecret string, _ time.Time) error {
	if s.createErr != nil {
		return s.createErr
	}

	s.sessions[key.SessionID] = account.Session{
		ID: key.SessionID, UserID: key.UserID, AppID: key.AppID, AppName: appName,
		Device: device, Country: country, RefreshSecret: refreshSecret, CreatedAt: time.Now(),
	}
	s.hashes[key.SessionID] = refreshHash

	return nil
}

func (s *store) GetByID(_ context.Context, key account.SessionKey) (account.Session, error) {
	one, ok := s.sessions[key.SessionID]
	if !ok || one.UserID != key.UserID || one.AppID != key.AppID {
		return account.Session{}, account.ErrSessionNotFound
	}

	return one, nil
}

func (s *store) GetBySessionID(_ context.Context, id string) (account.Session, error) {
	if s.getErr != nil {
		return account.Session{}, s.getErr
	}

	one, ok := s.sessions[id]
	if !ok {
		return account.Session{}, account.ErrSessionNotFound
	}

	return one, nil
}

func (s *store) GetByParam(_ context.Context, key account.SessionKey) ([]account.Session, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}

	var out []account.Session

	for _, id := range slices.Sorted(maps.Keys(s.sessions)) {
		one := s.sessions[id]
		if one.UserID == key.UserID && (key.AppID == 0 || one.AppID == key.AppID) {
			out = append(out, one)
		}
	}

	return out, nil
}

func (s *store) Revoke(_ context.Context, id string) error {
	if s.revokeErr != nil {
		return s.revokeErr
	}

	one := s.sessions[id]
	one.Status = 1
	s.sessions[id] = one

	return nil
}

func (s *store) RotateRefresh(_ context.Context, session account.Session, presented, next string, _, _ time.Duration) (account.RefreshRotation, error) {
	if s.rotateErr != nil {
		return 0, s.rotateErr
	}

	if s.rotation == account.RefreshRotated && s.hashes[session.ID] != presented {
		return account.RefreshReused, nil
	}

	if s.rotation == account.RefreshRotated {
		s.hashes[session.ID] = next
	}

	return s.rotation, nil
}

func (s *store) Touch(_ context.Context, id string) error {
	if s.touchErr != nil {
		return s.touchErr
	}

	one := s.sessions[id]
	now := time.Now()
	one.UpdatedAt = &now
	s.sessions[id] = one

	return nil
}

func (s *store) NameDevice(_ context.Context, id, device string) error {
	if s.nameErr != nil {
		return s.nameErr
	}

	one := s.sessions[id]
	one.Device = device
	s.sessions[id] = one

	return nil
}

// place names every address's country "DE".
type place struct{}

func (place) Place(string) (city, country string) { return "Berlin", "DE" }

// avatar shows every user with the avatar "steam.png".
type avatar struct{}

func (avatar) WithAvatar(_ context.Context, user account.User) account.User {
	user.SteamAvatar = "steam.png"
	return user
}

// fixture is the service over fakes, with alice (1, confirmed), bob (2, an ADMIN), carol (3,
// unconfirmed) and dave (4, blocked).
type fixture struct {
	svc   *Service
	users *users
	apps  *apps
	store *store
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	f := &fixture{
		users: &users{byID: map[int64]account.User{
			1: {ID: 1, Email: "alice@example.com", Provider: account.ProviderLocal, EmailVerified: true},
			2: {ID: 2, Email: "bob@example.com", Provider: account.ProviderLocal, EmailVerified: true, Role: account.RoleAdmin},
			3: {ID: 3, Email: "carol@example.com", Provider: account.ProviderLocal},
			4: {ID: 4, Email: "dave@example.com", Provider: account.ProviderLocal, EmailVerified: true, IsBlocked: true},
		}},
		apps:  &apps{},
		store: newStore(),
	}
	f.svc = New(slog.New(slog.DiscardHandler), f.users, f.apps, map[int32]string{appID: appSecret, 2: "other-secret"}, f.store, time.Minute, time.Hour)

	return f
}

// open opens a session of the user and returns its tokens.
func (f *fixture) open(t *testing.T, userID int64) account.LoginResponse {
	t.Helper()

	resp, err := f.svc.Open(context.Background(), f.users.byID[userID], appID, "203.0.113.1", "Mozilla/5.0 (X11; Linux x86_64) Firefox/120.0")
	require.NoError(t, err)

	return resp
}

// accessToken is an access token of the user for the session, signed with secret.
func accessToken(t *testing.T, userID int64, sessionID, secret string, role int32) string {
	t.Helper()

	signed, _, err := token.CreateAccessToken(userID, appID, sessionID, "x@example.com", role, time.Minute, secret)
	require.NoError(t, err)

	return signed
}
