package scenarios_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeInvites knows one code and records the accounts registered with it.
type fakeInvites struct {
	known      []byte
	registered []string
	created    []int64
	swept      int
}

func (f *fakeInvites) CreateInvite(_ context.Context, _ []byte, _ int32, createdBy int64, _ time.Time) (int64, error) {
	f.created = append(f.created, createdBy)
	return int64(len(f.created)), nil
}
func (f *fakeInvites) Invites(context.Context) ([]invites.Invite, error) { return nil, nil }
func (f *fakeInvites) RevokeInvite(context.Context, int64) error         { return nil }
func (f *fakeInvites) DeleteExpiredInvites(context.Context) (int64, error) {
	f.swept++
	return 0, nil
}

func (f *fakeInvites) RegisterWithInvite(_ context.Context, hash []byte, email, _, _ string) error {
	if !bytes.Equal(hash, f.known) {
		return account.ErrInviteInvalid
	}

	f.registered = append(f.registered, email)

	return nil
}

func TestRegister_ClosedNeedsAnInvite(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService(t)
	store := &fakeInvites{known: invites.Hash("abc")}
	svc.WithInvites(store, false, false)

	// People type codes: case and spaces do not matter.
	require.NoError(t, svc.Register(context.Background(), "a@example.com", "alice", "password1", " ABC "))
	err := svc.Register(context.Background(), "b@example.com", "bob", "password1", "nope")

	require.ErrorIs(t, err, ErrInvalidInvite)
	assert.Equal(t, []string{"a@example.com"}, store.registered)
}

func TestRegister_OpenIgnoresInvites(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService(t)
	store := &fakeInvites{}
	svc.WithInvites(store, true, false)

	require.NoError(t, svc.Register(context.Background(), "a@example.com", "alice", "password1", ""))
	assert.Empty(t, store.registered)
}

func TestCreateInvite_OnlyForAdmins(t *testing.T) {
	t.Parallel()
	svc, users, sessions := newService(t)
	store := &fakeInvites{}
	svc.WithInvites(store, false, false)

	admin := adminToken(t, users, sessions)

	activeSession(sessions, "alice-session", 1)

	_, _, _, err := svc.CreateInvite(context.Background(), testApp.ID, sessionToken(t, 1, "alice-session"))
	require.ErrorIs(t, err, ErrNotAdmin)

	id, code, expiresAt, err := svc.CreateInvite(context.Background(), testApp.ID, admin)
	require.NoError(t, err)
	assert.Equal(t, int64(1), id)
	assert.NotEmpty(t, code)
	assert.Equal(t, 1, store.swept, "a new invite sweeps the expired ones")
	assert.WithinDuration(t, time.Now().Add(invites.TTL), expiresAt, time.Minute)
	assert.Equal(t, []int64{9}, store.created)
}

// The right is checked now, not when the token was issued: a token still valid by its
// expiry and its role claim does not pass once the role or the session is gone.
func TestCreateInvite_StaleAdminTokenIsRefused(t *testing.T) {
	t.Parallel()
	svc, users, sessions := newService(t)
	svc.WithInvites(&fakeInvites{}, false, false)

	admin := adminToken(t, users, sessions)

	demoted := users.users["admin@example.com"]
	demoted.Role = 0
	users.users["admin@example.com"] = demoted
	_, _, _, err := svc.CreateInvite(context.Background(), testApp.ID, admin)
	require.ErrorIs(t, err, ErrNotAdmin)

	demoted.Role = 1
	users.users["admin@example.com"] = demoted

	delete(sessions.sessions, "admin-session")

	_, _, _, err = svc.CreateInvite(context.Background(), testApp.ID, admin)
	assert.ErrorIs(t, err, ErrSessionRevoked)
}

func TestRegister_StoresEmailInLowerCase(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService(t)
	store := &fakeInvites{known: invites.Hash("abc")}
	svc.WithInvites(store, false, false)

	require.NoError(t, svc.Register(context.Background(), " Bob@Example.com ", "bob", "password1", "abc"))

	assert.Equal(t, []string{"bob@example.com"}, store.registered)
}
