package invites

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

var errStore = errors.New("store is down")

// store keeps the invites in memory; each err field fails its call.
type store struct {
	invites    map[int64]Invite
	hashes     map[int64][]byte
	createdBy  map[int64]int64
	registered []string
	swept      int
	sweep      int64

	createErr, listErr, revokeErr, sweepErr, registerErr error
}

func newStore() *store {
	return &store{invites: map[int64]Invite{}, hashes: map[int64][]byte{}, createdBy: map[int64]int64{}}
}

func (s *store) CreateInvite(_ context.Context, codeHash []byte, role int32, createdBy int64, expiresAt time.Time) (int64, error) {
	if s.createErr != nil {
		return 0, s.createErr
	}

	id := int64(len(s.invites) + 1)
	s.invites[id] = Invite{ID: id, Role: role, ExpiresAt: expiresAt}
	s.hashes[id] = codeHash
	s.createdBy[id] = createdBy

	return id, nil
}

func (s *store) Invites(context.Context) ([]Invite, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}

	var out []Invite
	for _, inv := range s.invites {
		out = append(out, inv)
	}

	return out, nil
}

func (s *store) RevokeInvite(_ context.Context, id int64) error {
	if s.revokeErr != nil {
		return s.revokeErr
	}

	if _, ok := s.invites[id]; !ok {
		return account.ErrInviteInvalid
	}

	delete(s.invites, id)

	return nil
}

func (s *store) DeleteExpiredInvites(context.Context) (int64, error) {
	s.swept++
	return s.sweep, s.sweepErr
}

func (s *store) RegisterWithInvite(_ context.Context, codeHash []byte, email, _, _ string) error {
	if s.registerErr != nil {
		return s.registerErr
	}

	for id, hash := range s.hashes {
		if bytes.Equal(hash, codeHash) {
			delete(s.hashes, id)
			s.registered = append(s.registered, email)

			return nil
		}
	}

	return account.ErrInviteInvalid
}

// admins knows the ADMIN token "admin" of user 9; any other token is not an ADMIN's.
type admins struct{}

func (admins) Admin(_ context.Context, _ int32, accessToken string) (account.User, error) {
	if accessToken != "admin" {
		return account.User{}, errNotAdmin
	}

	return account.User{ID: 9, Role: account.RoleAdmin}, nil
}

var errNotAdmin = errors.New("not an admin")

func newService(s *store) *Service {
	return New(slog.New(slog.DiscardHandler), s, admins{})
}

// An ADMIN's invite is a player's, made by the ADMIN; its code registers once.
func TestCreate_AndRegister(t *testing.T) {
	t.Parallel()

	s := newStore()
	s.sweep = 2
	svc := newService(s)
	ctx := context.Background()

	id, code, expires, err := svc.Create(ctx, 1, "admin")
	require.NoError(t, err)
	assert.Equal(t, int32(0), s.invites[id].Role)
	assert.Equal(t, int64(9), s.createdBy[id])
	assert.WithinDuration(t, time.Now().Add(TTL), expires, time.Minute)
	assert.Equal(t, 1, s.swept, "a new invite sweeps the expired ones")

	require.NoError(t, svc.Register(ctx, " "+code+" ", "a@example.com", "a", "hash"))
	require.ErrorIs(t, svc.Register(ctx, code, "b@example.com", "b", "hash"), ErrInvalidInvite)
	assert.Equal(t, []string{"a@example.com"}, s.registered)

	s.registerErr = errStore
	require.ErrorIs(t, svc.Register(ctx, code, "b@example.com", "b", "hash"), errStore)
}

// Only an ADMIN makes, lists and revokes invites on the site.
func TestSite_NeedsAnAdmin(t *testing.T) {
	t.Parallel()

	svc := newService(newStore())
	ctx := context.Background()

	_, _, _, err := svc.Create(ctx, 1, "player")
	require.ErrorIs(t, err, errNotAdmin)
	_, err = svc.List(ctx, 1, "player")
	require.ErrorIs(t, err, errNotAdmin)
	require.ErrorIs(t, svc.Revoke(ctx, 1, "player", 1), errNotAdmin)
}

func TestListAndRevoke(t *testing.T) {
	t.Parallel()

	s := newStore()
	svc := newService(s)
	ctx := context.Background()

	id, _, _, err := svc.Create(ctx, 1, "admin")
	require.NoError(t, err)

	list, err := svc.List(ctx, 1, "admin")
	require.NoError(t, err)
	assert.Len(t, list, 1)

	require.NoError(t, svc.Revoke(ctx, 1, "admin", id))
	require.ErrorIs(t, svc.Revoke(ctx, 1, "admin", id), ErrInvalidInvite, "revoked already")

	s.revokeErr = errStore
	require.ErrorIs(t, svc.Revoke(ctx, 1, "admin", id), errStore)

	s.listErr = errStore
	_, err = svc.List(ctx, 1, "admin")
	require.ErrorIs(t, err, errStore)
}

// The owner makes an invite of either role, names no maker, and revokes any.
func TestOwner(t *testing.T) {
	t.Parallel()

	s := newStore()
	svc := newService(s)
	ctx := context.Background()

	id, _, _, err := svc.CreateByOwner(ctx, account.RoleAdmin)
	require.NoError(t, err)
	assert.Equal(t, account.RoleAdmin, s.invites[id].Role)
	assert.Zero(t, s.createdBy[id])

	_, _, _, err = svc.CreateByOwner(ctx, 7)
	require.Error(t, err, "no role 7")

	list, err := svc.ListByOwner(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 1)

	require.NoError(t, svc.RevokeByOwner(ctx, id))
	require.ErrorIs(t, svc.RevokeByOwner(ctx, id), ErrInvalidInvite)

	s.createErr = errStore
	_, _, _, err = svc.CreateByOwner(ctx, 0)
	require.ErrorIs(t, err, errStore)
	_, _, _, err = svc.Create(ctx, 1, "admin")
	require.ErrorIs(t, err, errStore)
}

// A sweep that fails is only logged.
func TestDeleteExpired_Fails(t *testing.T) {
	t.Parallel()

	s := newStore()
	s.sweepErr = errStore

	newService(s).DeleteExpired(context.Background())
	assert.Equal(t, 1, s.swept)
}
