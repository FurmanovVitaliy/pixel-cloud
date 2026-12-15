package admin

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
)

var errStore = errors.New("store is down")

// users keeps the accounts in id order; each err field fails its call.
type users struct {
	list    []account.User
	deleted []int64

	listErr, getErr, updateErr, deleteErr error
	// unreadable makes UserByID answer with the user and ErrEmailUnreadable.
	unreadable bool
}

func (u *users) find(id int64) int {
	return slices.IndexFunc(u.list, func(one account.User) bool { return one.ID == id })
}

func (u *users) Users(context.Context) ([]account.User, error) {
	return u.list, u.listErr
}

func (u *users) UsersAfter(_ context.Context, afterID int64, limit int) ([]account.User, error) {
	if u.listErr != nil {
		return nil, u.listErr
	}

	var out []account.User

	for i := range u.list {
		if u.list[i].ID > afterID && len(out) < limit {
			out = append(out, u.list[i])
		}
	}

	return out, nil
}

func (u *users) UserByID(_ context.Context, id int64) (account.User, error) {
	if u.getErr != nil {
		return account.User{}, u.getErr
	}

	i := u.find(id)
	if i < 0 {
		return account.User{}, account.ErrUserNotFound
	}

	if u.unreadable {
		return u.list[i], account.ErrEmailUnreadable
	}

	return u.list[i], nil
}

func (u *users) UserByEmail(_ context.Context, email string) (account.User, error) {
	if u.getErr != nil {
		return account.User{}, u.getErr
	}

	for i := range u.list {
		if u.list[i].Email == email {
			return u.list[i], nil
		}
	}

	return account.User{}, account.ErrUserNotFound
}

func (u *users) Update(_ context.Context, id int64, _, _, _, _ *string, blocked *bool) error {
	if u.updateErr != nil {
		return u.updateErr
	}

	u.list[u.find(id)].IsBlocked = *blocked

	return nil
}

func (u *users) Delete(_ context.Context, id int64) error {
	if u.deleteErr != nil {
		return u.deleteErr
	}

	u.deleted = append(u.deleted, id)

	return nil
}

// sessions keeps the login sessions; each err field fails its call.
type sessions struct {
	byID map[string]account.Session

	listErr, getErr, revokeErr error
}

func (s *sessions) GetByParam(_ context.Context, key account.SessionKey) ([]account.Session, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}

	var out []account.Session

	for _, id := range []string{"a1", "a2", "b1", "c1"} {
		if one, ok := s.byID[id]; ok && one.UserID == key.UserID {
			out = append(out, one)
		}
	}

	return out, nil
}

func (s *sessions) GetBySessionID(_ context.Context, id string) (account.Session, error) {
	if s.getErr != nil {
		return account.Session{}, s.getErr
	}

	one, ok := s.byID[id]
	if !ok {
		return account.Session{}, account.ErrSessionNotFound
	}

	return one, nil
}

func (s *sessions) Revoke(_ context.Context, id string) error {
	if s.revokeErr != nil {
		return s.revokeErr
	}

	one := s.byID[id]
	one.Status = 1
	s.byID[id] = one

	return nil
}

// invitations answers the owner's invite calls with fixed values.
type invitations struct{}

func (invitations) CreateByOwner(context.Context, int32) (int64, string, time.Time, error) {
	return 5, "code", time.Unix(1, 0), nil
}

func (invitations) ListByOwner(context.Context) ([]invites.Invite, error) {
	return []invites.Invite{{ID: 5}}, nil
}

func (invitations) RevokeByOwner(context.Context, int64) error { return nil }

type fixture struct {
	svc      *Service
	users    *users
	sessions *sessions
}

// newFixture: alice (1, an ADMIN) with sessions a1 and a2 (revoked), bob (2) with b1, carol (3,
// an ADMIN, blocked).
func newFixture() *fixture {
	f := &fixture{
		users: &users{list: []account.User{
			{ID: 1, Email: "alice@example.com", Role: account.RoleAdmin},
			{ID: 2, Email: "bob@example.com"},
			{ID: 3, Email: "carol@example.com", Role: account.RoleAdmin, IsBlocked: true},
		}},
		sessions: &sessions{byID: map[string]account.Session{
			"a1": {ID: "a1", UserID: 1},
			"a2": {ID: "a2", UserID: 1, Status: 1},
			"b1": {ID: "b1", UserID: 2},
		}},
	}
	f.svc = New(slog.New(slog.DiscardHandler), f.users, f.sessions, invitations{})

	return f
}

// The lists come a page at a time, by user id.
func TestPages(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()

	page, next, err := f.svc.Users(ctx, Page{Size: 2})
	require.NoError(t, err)
	assert.Len(t, page, 2)
	assert.Equal(t, int64(2), next)

	page, next, err = f.svc.Users(ctx, Page{AfterID: next})
	require.NoError(t, err)
	assert.Len(t, page, 1)
	assert.Zero(t, next)

	logins, next, err := f.svc.LoginSessions(ctx, Page{Size: 1})
	require.NoError(t, err)
	assert.Len(t, logins, 2, "alice's, revoked ones too")
	assert.Equal(t, int64(1), next)

	f.sessions.listErr = errStore
	_, _, err = f.svc.LoginSessions(ctx, Page{})
	require.ErrorIs(t, err, errStore)

	f.users.listErr = errStore
	_, _, err = f.svc.LoginSessions(ctx, Page{})
	require.ErrorIs(t, err, errStore)
}

func TestRevokeLoginSession(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()

	require.NoError(t, f.svc.RevokeLoginSession(ctx, "b1"))
	assert.Equal(t, int32(1), f.sessions.byID["b1"].Status)
	require.ErrorIs(t, f.svc.RevokeLoginSession(ctx, "nope"), account.ErrUnknownSession)

	f.sessions.revokeErr = errStore
	require.ErrorIs(t, f.svc.RevokeLoginSession(ctx, "b1"), errStore)

	f.sessions.getErr = errStore
	require.ErrorIs(t, f.svc.RevokeLoginSession(ctx, "b1"), errStore)
}

// A block ends the live sessions; an unblock leaves them; an unknown user is refused, one whose
// email does not open is not.
func TestSetBlocked(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()

	require.NoError(t, f.svc.SetBlocked(ctx, 2, true))
	assert.True(t, f.users.list[1].IsBlocked)
	assert.Equal(t, int32(1), f.sessions.byID["b1"].Status)

	require.NoError(t, f.svc.SetBlocked(ctx, 2, false))
	assert.False(t, f.users.list[1].IsBlocked)

	require.ErrorIs(t, f.svc.SetBlocked(ctx, 9, true), account.ErrUnknownUser)

	f.users.unreadable = true
	require.NoError(t, f.svc.SetBlocked(ctx, 2, true))

	f.sessions.revokeErr = errStore
	require.ErrorIs(t, f.svc.SetBlocked(ctx, 1, true), errStore, "blocked, but a session did not end")

	f.sessions.listErr = errStore
	require.ErrorIs(t, f.svc.SetBlocked(ctx, 1, true), errStore)

	f.users.updateErr = errStore
	require.ErrorIs(t, f.svc.SetBlocked(ctx, 1, true), errStore)

	f.users.getErr = errStore
	require.ErrorIs(t, f.svc.SetBlocked(ctx, 1, true), errStore)
}

// The last ADMIN who can log in is not deleted; a player is, with their sessions ended.
func TestDeleteUser(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()

	require.ErrorIs(t, f.svc.DeleteUser(ctx, 1), ErrLastAdmin, "carol is blocked")
	require.NoError(t, f.svc.DeleteUser(ctx, 3), "alice stays")

	require.NoError(t, f.svc.DeleteUser(ctx, 2))
	assert.Equal(t, []int64{3, 2}, f.users.deleted)
	assert.Equal(t, int32(1), f.sessions.byID["b1"].Status)

	require.ErrorIs(t, f.svc.DeleteUser(ctx, 9), account.ErrUnknownUser)

	f.users.deleteErr = errStore
	require.ErrorIs(t, f.svc.DeleteUser(ctx, 2), errStore)

	f.sessions.listErr = errStore
	require.ErrorIs(t, f.svc.DeleteUser(ctx, 2), errStore)

	f.users.listErr = errStore
	require.ErrorIs(t, f.svc.DeleteUser(ctx, 3), errStore)
}

func TestInvites(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()

	id, code, _, err := f.svc.CreateInvite(ctx, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(5), id)
	assert.Equal(t, "code", code)

	list, err := f.svc.Invites(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 1)
	require.NoError(t, f.svc.RevokeInvite(ctx, 5))
}

// admins knows the ADMIN token "admin" of user 1.
type admins struct{}

func (admins) Admin(_ context.Context, _ int32, accessToken string) (account.User, error) {
	if accessToken != "admin" {
		return account.User{}, errNotAdmin
	}

	return account.User{ID: 1}, nil
}

var errNotAdmin = errors.New("not an admin")

type ender struct {
	users []int64
	err   error
}

func (e *ender) EndAll(_ context.Context, userID int64, _ string) error {
	e.users = append(e.users, userID)
	return e.err
}

// An ADMIN of the site blocks a user by email and ends their sessions.
func TestSiteBlock(t *testing.T) {
	t.Parallel()

	f := newFixture()
	end := &ender{}
	site := NewSite(slog.New(slog.DiscardHandler), admins{}, f.users, end)
	ctx := context.Background()

	require.NoError(t, site.Block(ctx, 1, "admin", "bob@example.com"))
	assert.True(t, f.users.list[1].IsBlocked)
	assert.Equal(t, []int64{2}, end.users)

	require.ErrorIs(t, site.Block(ctx, 1, "player", "bob@example.com"), errNotAdmin)
	require.ErrorIs(t, site.Block(ctx, 1, "admin", "nobody@example.com"), account.ErrUnknownUser)

	end.err = errStore

	require.NoError(t, site.Block(ctx, 1, "admin", "bob@example.com"), "sessions that did not end are logged")

	f.users.updateErr = errStore

	require.ErrorIs(t, site.Block(ctx, 1, "admin", "bob@example.com"), ErrBlockFailed)

	f.users.getErr = errStore
	require.ErrorIs(t, site.Block(ctx, 1, "admin", "bob@example.com"), errStore)
}
