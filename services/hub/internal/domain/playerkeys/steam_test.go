package playerkeys

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The Steam sign-in is kept only newer, wrapped for the player's devices; a new device gets its
// wrap of the version the hub has, and a revoked one's wrap is given no more.
func TestSteamSignIn(t *testing.T) {
	t.Parallel()
	s, user := newService(t)
	ctx := context.Background()
	id := newIdentity(t, user)

	phone, err := s.AddDevice(ctx, user, id.device(t, "Phone", KindBrowser, "", nil), id.public(t))
	require.NoError(t, err)

	laptop, err := s.AddDevice(ctx, user, id.device(t, "Laptop", KindBrowser, "", nil), nil)
	require.NoError(t, err)

	none, err := s.SteamSignIn(ctx, user)
	require.NoError(t, err)
	assert.Nil(t, none)

	first := SteamSignIn{Version: 1, Sealed: []byte("sealed"), Wraps: Wraps{phone.ID: []byte("w")}}
	require.ErrorIs(t, s.SetSteamSignIn(ctx, user, SteamSignIn{Version: 1, Sealed: []byte("s"), Wraps: Wraps{"stranger": []byte("w")}}), ErrNoDevice)
	require.ErrorIs(t, s.SetSteamSignIn(ctx, user, SteamSignIn{Version: 1, Wraps: Wraps{phone.ID: []byte("w")}}), ErrBadDevice)
	require.NoError(t, s.SetSteamSignIn(ctx, user, first))
	require.ErrorIs(t, s.SetSteamSignIn(ctx, user, first), ErrOlderSignIn, "the same version again")

	require.NoError(t, s.AddSteamSignInWrap(ctx, user, 7, laptop.ID, []byte("old")), "a wrap of a version gone is left out")
	require.NoError(t, s.AddSteamSignInWrap(ctx, user, 1, laptop.ID, []byte("v")))

	got, err := s.SteamSignIn(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, SteamSignIn{Version: 1, Sealed: []byte("sealed"), Wraps: Wraps{phone.ID: []byte("w"), laptop.ID: []byte("v")}}, *got)

	require.NoError(t, s.RemoveDevice(ctx, user, laptop.ID, id.handover(t, newIdentity(t, user), laptop.ID, []Device{phone, laptop})))
	got, err = s.SteamSignIn(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, Wraps{phone.ID: []byte("w")}, got.Wraps)

	require.NoError(t, s.SetSteamSignIn(ctx, user, SteamSignIn{Version: 2, Sealed: []byte("renewed"), Wraps: Wraps{phone.ID: []byte("x")}}))
	got, err = s.SteamSignIn(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, uint64(2), got.Version)
	assert.Equal(t, []byte("renewed"), got.Sealed)
}
