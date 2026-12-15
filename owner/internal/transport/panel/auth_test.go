package panel

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/authadmin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeAuth records the calls in order, shared with fakeHub's DeleteSaves through calls.
type fakeAuth struct {
	users    []authadmin.User
	logins   []authadmin.LoginSession
	invites  []authadmin.Invite
	calls    *[]string
	revoked  []string
	blocked  map[int64]bool
	failNext error
}

func (f *fakeAuth) record(c string) { *f.calls = append(*f.calls, c) }

func (f *fakeAuth) Users(context.Context) ([]authadmin.User, error) { return f.users, nil }

func (f *fakeAuth) LoginSessions(context.Context) ([]authadmin.LoginSession, error) {
	return f.logins, nil
}

func (f *fakeAuth) RevokeLoginSession(_ context.Context, id string) error {
	f.revoked = append(f.revoked, id)
	return nil
}

func (f *fakeAuth) SetBlocked(_ context.Context, id int64, blocked bool) error {
	if err := f.failNext; err != nil {
		f.failNext = nil
		return err
	}

	if blocked {
		f.record("block")
	} else {
		f.record("unblock")
	}

	f.blocked[id] = blocked

	return nil
}

func (f *fakeAuth) CreateInvite(_ context.Context, role int32) (authadmin.CreatedInvite, error) {
	return authadmin.CreatedInvite{ID: 9, Code: "SECRET-CODE-42", Expires: time.Now().Add(7 * 24 * time.Hour)}, nil
}
func (f *fakeAuth) Invites(context.Context) ([]authadmin.Invite, error) { return f.invites, nil }
func (f *fakeAuth) RevokeInvite(context.Context, int64) error           { return nil }
func (f *fakeAuth) DeleteUser(_ context.Context, id int64) error {
	f.record("delete-user")
	return nil
}

type fakeHubSaves struct {
	fakeHub
	calls *[]string
	fail  error
}

func (f *fakeHubSaves) DeleteSaves(_ context.Context, id int64) error {
	if f.fail != nil {
		return f.fail
	}

	*f.calls = append(*f.calls, "delete-saves")

	return nil
}

func withAuth(t *testing.T, p *testPanel, users ...authadmin.User) (*fakeAuth, *fakeHubSaves) {
	t.Helper()

	calls := &[]string{}
	a := &fakeAuth{users: users, calls: calls, blocked: map[int64]bool{}}
	h := &fakeHubSaves{calls: calls}
	p.s.auth = func(context.Context) (authClient, error) { return a, nil }
	p.s.hub = func(context.Context) (hubClient, error) { return h, nil }

	return a, h
}

var (
	ownerUser = authadmin.User{ID: 1, Email: "owner@example.com", Username: "owner", Role: 1}
	bob       = authadmin.User{ID: 2, Email: "bob@example.com", Username: "bob"}
)

func journalText(t *testing.T, p *testPanel) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(p.dir.Path(), journalFile))
	require.NoError(t, err)

	return string(data)
}

func TestUsers_ShownWithTheirEmail(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, _ := withAuth(t, p, ownerUser, bob)
	a.logins = []authadmin.LoginSession{{ID: "s-1", UserID: 2}, {ID: "s-2", UserID: 2, Revoked: true}}
	body := p.do(httptestGet(t, "/users")).Body.String()
	assert.Contains(t, body, "bob@example.com")
	assert.Contains(t, body, "1 login")
}

// A user whose email auth cannot open is listed and can be deleted by id.
func TestUsers_EmailThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	withAuth(t, p, ownerUser, authadmin.User{ID: 3, Username: "carol"})
	body := p.do(httptestGet(t, "/users")).Body.String()
	assert.Contains(t, body, "email does not open")
	assert.Contains(t, body, "Delete user #3?")
}

// Blocking is journaled by user id, never by email.
func TestUsers_BlockUnblock(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, _ := withAuth(t, p, ownerUser, bob)
	require.Equal(t, http.StatusOK, p.post("/users/block", url.Values{"id": {"2"}, "blocked": {"yes"}}).Code)
	assert.True(t, a.blocked[2])
	p.post("/users/block", url.Values{"id": {"2"}, "blocked": {"no"}})
	assert.False(t, a.blocked[2])
	journal := journalText(t, p)
	assert.Contains(t, journal, `"action":"block","user":2`)
	assert.NotContains(t, journal, "bob@example.com")
}

// Deleting blocks the user, deletes their copy in the hub, then the account (as invite -delete).
func TestUsers_Delete(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, _ := withAuth(t, p, ownerUser, bob)
	body := p.post("/users/delete", url.Values{"id": {"2"}}).Body.String()
	assert.Contains(t, body, "deleted")
	assert.Equal(t, []string{"block", "delete-saves", "delete-user"}, *a.calls)
	assert.NotContains(t, journalText(t, p), "bob@example.com")
}

// A hub that does not answer leaves the account, blocked, and a way to finish.
func TestUsers_DeleteHubFails(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, h := withAuth(t, p, ownerUser, bob)
	h.fail = errors.New("the forward to the VPS ended")
	body := p.post("/users/delete", url.Values{"id": {"2"}}).Body.String()
	assert.Contains(t, body, "the forward to the VPS ended")
	assert.Contains(t, body, `hx-post="/users/delete"`)
	assert.Equal(t, []string{"block"}, *a.calls)

	h.fail = nil

	p.post("/users/delete", url.Values{"id": {"2"}})
	assert.Equal(t, []string{"block", "block", "delete-saves", "delete-user"}, *a.calls)
}

// The last ADMIN who can log in is refused before anything is done to them; a blocked ADMIN
// does not count.
func TestUsers_DeleteLastAdminRefused(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	blockedAdmin := authadmin.User{ID: 3, Email: "old@example.com", Role: 1, Blocked: true}
	a, _ := withAuth(t, p, ownerUser, bob, blockedAdmin)
	body := p.post("/users/delete", url.Values{"id": {"1"}}).Body.String()
	assert.Contains(t, body, "last ADMIN")
	assert.NotContains(t, body, "could not list the users")
	assert.NotContains(t, body, "Finish deleting")
	assert.Empty(t, *a.calls)

	p.post("/users/delete", url.Values{"id": {"3"}})
	assert.Equal(t, []string{"block", "delete-saves", "delete-user"}, *a.calls, "the blocked ADMIN goes")
}

// A block that failed leaves the user as they were: the panel does not say they are blocked.
func TestUsers_DeleteBlockFails(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, _ := withAuth(t, p, ownerUser, bob)
	a.failNext = errors.New("auth is restarting")
	body := p.post("/users/delete", url.Values{"id": {"2"}}).Body.String()
	assert.Contains(t, body, "could not block the user")
	assert.NotContains(t, body, "stays blocked")
	assert.Contains(t, body, "Finish deleting")
}

// Finishing a deletion whose answer was lost finds the user gone, and says so.
func TestUsers_DeleteAlreadyDone(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, _ := withAuth(t, p, ownerUser)
	body := p.post("/users/delete", url.Values{"id": {"2"}}).Body.String()
	assert.Contains(t, body, "already deleted")
	assert.NotContains(t, body, "not deleted")
	assert.Empty(t, *a.calls)
}

func TestLogins_Revoke(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, _ := withAuth(t, p, ownerUser, bob)
	a.logins = []authadmin.LoginSession{{ID: "s-1", UserID: 2, Device: "Firefox on Linux", Country: "DE", LastActive: time.Now()}}
	body := p.do(httptestGet(t, "/logins")).Body.String()
	assert.Contains(t, body, "bob@example.com")
	assert.Contains(t, body, "Firefox on Linux")
	p.post("/logins/revoke", url.Values{"id": {"s-1"}})
	assert.Equal(t, []string{"s-1"}, a.revoked)
}

// The invite code is shown once, to give to the person, and kept nowhere by the panel.
func TestInvites_CodeShownOnce(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, _ := withAuth(t, p, ownerUser, bob)
	body := p.post("/invites/create", url.Values{"role": {"0"}}).Body.String()
	assert.Contains(t, body, "SECRET-CODE-42")

	a.invites = []authadmin.Invite{{ID: 9, Expires: time.Now().Add(time.Hour)}}

	assert.NotContains(t, p.do(httptestGet(t, "/invites")).Body.String(), "SECRET-CODE-42")
	assert.NotContains(t, journalText(t, p), "SECRET-CODE-42")
	assert.Contains(t, journalText(t, p), `"action":"invite","invite":9,"role":"USER"`)

	assert.Contains(t, p.post("/invites/create", url.Values{"role": {"5"}}).Body.String(), "role")
}

// Revoking all of an account's logins revokes its live ones only, not another account's.
func TestRevokeUserLogins(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	a, _ := withAuth(t, p)
	a.logins = []authadmin.LoginSession{
		{ID: "s1", UserID: 7}, {ID: "s2", UserID: 7}, {ID: "s3", UserID: 7, Revoked: true}, {ID: "s4", UserID: 8},
	}

	body := p.post("/logins/revoke-user", url.Values{"id": {"7"}}).Body.String()

	assert.Contains(t, body, "2 login(s) of user #7 revoked")
	assert.Equal(t, []string{"s1", "s2"}, a.revoked)
	assert.Contains(t, p.post("/logins/revoke-user", url.Values{"id": {"x"}}).Body.String(), "no such user")
}
