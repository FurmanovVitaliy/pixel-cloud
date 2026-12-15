package playerkeys

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newService uses database 14 of the test Redis, apart from the one the policy tests empty, and
// does not empty it: each test has players of its own.
func newService(t *testing.T) (*Service, string) {
	t.Helper()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	client, err := redisClient.New(context.Background(), &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: 14,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	raw := make([]byte, 6)
	_, _ = rand.Read(raw)

	return New(client), "user_test_" + hex.EncodeToString(raw)
}

// identity is a player's identity key, signing as WebCrypto does (r‖s).
type identity struct {
	key  *ecdsa.PrivateKey
	user string
}

func newIdentity(t *testing.T, user string) identity {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	return identity{key: key, user: user}
}

func (id identity) public(t *testing.T) []byte {
	t.Helper()

	pub, err := id.key.PublicKey.ECDH()
	require.NoError(t, err)

	return pub.Bytes()
}

func (id identity) sign(t *testing.T, message []byte) []byte {
	t.Helper()

	digest := sha256.Sum256(message)
	r, s, err := ecdsa.Sign(rand.Reader, id.key, digest[:])
	require.NoError(t, err)

	return append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
}

// device makes a device of the kind, signed by the identity key.
func (id identity) device(t *testing.T, name, kind, credential string, sealed []byte) Device {
	t.Helper()

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	pub := key.PublicKey().Bytes()

	// A browser's key is tied to a login session; the others to none.
	session := ""
	if kind == KindBrowser {
		session = "session-" + name
	}

	return Device{
		Name: name, Kind: kind, CredentialID: credential, PublicKey: pub, SealedPrivate: sealed, Session: session,
		Endorsement:     id.sign(t, trust.DeviceMessage(id.user, kind, name, session, pub, credential)),
		WrappedIdentity: []byte("wrapped identity"),
	}
}

// handover revokes the device, handing over from id to next: next signs the staying devices.
func (id identity) handover(t *testing.T, next identity, revoked string, staying []Device) Handover {
	t.Helper()

	h := Handover{
		NewIdentity: next.public(t),
		Signature:   id.sign(t, trust.RevokeMessage(id.user, revoked, next.public(t))),
		Devices:     map[string]Reendorsement{},
	}

	for i := range staying {
		d := &staying[i]
		if d.ID == revoked {
			continue
		}

		h.Devices[d.ID] = Reendorsement{
			Endorsement:     next.sign(t, trust.DeviceMessage(id.user, d.Kind, d.Name, d.Session, d.PublicKey, d.CredentialID)),
			WrappedIdentity: []byte("wrapped new identity"),
		}
	}

	return h
}

// The first device brings the player's identity key and every device is signed by it; a
// revocation hands over to a new key that signs the staying devices, so the revoked device's
// old key lets nothing in; the last device stays.
func TestDevices(t *testing.T) {
	t.Parallel()
	s, user := newService(t)
	ctx := context.Background()
	id := newIdentity(t, user)
	sealed := []byte("sealed private key")

	devices, err := s.Devices(ctx, user)
	require.NoError(t, err)
	assert.Empty(t, devices)

	_, err = s.AddDevice(ctx, user, id.device(t, "Phone", KindBrowser, "", nil), nil)
	require.ErrorIs(t, err, ErrBadDevice, "the first device brings the identity key")

	phone, err := s.AddDevice(ctx, user, id.device(t, "Phone", KindPasskey, "cred", sealed), id.public(t))
	require.NoError(t, err)
	assert.NotEmpty(t, phone.ID)

	kept, err := s.Identity(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, id.public(t), kept)

	code, err := s.AddDevice(ctx, user, id.device(t, "Recovery code", KindRecovery, "", sealed), nil)
	require.NoError(t, err)

	thief := newIdentity(t, user)
	_, err = s.AddDevice(ctx, user, thief.device(t, "Thief", KindBrowser, "", nil), nil)
	require.ErrorIs(t, err, ErrNotSigned, "a device another key signed")

	_, err = s.AddDevice(ctx, user, thief.device(t, "Thief", KindBrowser, "", nil), thief.public(t))
	require.ErrorIs(t, err, ErrNotSigned, "another identity key once the player has one")

	forged := id.device(t, "Forged", KindBrowser, "", nil)
	forged.PublicKey = phone.PublicKey
	_, err = s.AddDevice(ctx, user, forged, nil)
	require.ErrorIs(t, err, ErrNotSigned, "a signature of another device")

	renamed := id.device(t, "Laptop", KindBrowser, "", nil)
	renamed.Name = "Phone"
	_, err = s.AddDevice(ctx, user, renamed, nil)
	require.ErrorIs(t, err, ErrNotSigned, "a name the identity key did not sign")

	moved := id.device(t, "Laptop", KindBrowser, "", nil)
	moved.Session = "another-login"
	_, err = s.AddDevice(ctx, user, moved, nil)
	require.ErrorIs(t, err, ErrNotSigned, "a session the identity key did not sign")

	unbound := id.device(t, "Laptop", KindBrowser, "", nil)
	unbound.Session = ""
	_, err = s.AddDevice(ctx, user, unbound, nil)
	require.ErrorIs(t, err, ErrBadDevice, "a browser's key without its login")

	for name, bad := range map[string]Device{
		"unknown kind":                    id.device(t, "x", "token", "", nil),
		"passkey without its id":          id.device(t, "x", KindPasskey, "", sealed),
		"passkey without its private key": id.device(t, "x", KindPasskey, "cred", nil),
		"a recovery with an id":           id.device(t, "x", KindRecovery, "cred", sealed),
		"a browser key the hub would see": id.device(t, "x", KindBrowser, "", sealed),
		"no name":                         id.device(t, "", KindBrowser, "", nil),
	} {
		_, addErr := s.AddDevice(ctx, user, bad, nil)
		require.ErrorIs(t, addErr, ErrBadDevice, name)
	}

	all := []Device{phone, code}

	require.ErrorIs(t, s.RemoveDevice(ctx, user, phone.ID, thief.handover(t, newIdentity(t, user), phone.ID, all)), ErrNotSigned, "the thief's key")
	require.ErrorIs(t, s.RemoveDevice(ctx, user, phone.ID, id.handover(t, id, phone.ID, all)), ErrNotSigned, "no new identity key")

	next := newIdentity(t, user)
	partial := id.handover(t, next, phone.ID, all)
	delete(partial.Devices, code.ID)
	require.ErrorIs(t, s.RemoveDevice(ctx, user, phone.ID, partial), ErrNotSigned, "a staying device not signed anew")

	require.NoError(t, s.RemoveDevice(ctx, user, phone.ID, id.handover(t, next, phone.ID, all)))

	kept, err = s.Identity(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, next.public(t), kept, "the revocation handed over to the new key")

	chain, err := s.Chain(ctx, user)
	require.NoError(t, err)
	require.Len(t, chain, 2)
	assert.Equal(t, id.public(t), chain[0].Identity)
	assert.Equal(t, phone.ID, chain[1].Revoked)

	// The revoked phone knew the old key: it lets nothing in any more.
	_, err = s.AddDevice(ctx, user, id.device(t, "Phone again", KindBrowser, "", nil), nil)
	require.ErrorIs(t, err, ErrNotSigned, "a device the old key signed")

	devices, err = s.Devices(ctx, user)
	require.NoError(t, err)
	require.Len(t, devices, 1)
	assert.Equal(t, code.ID, devices[0].ID)

	require.ErrorIs(t, s.RemoveDevice(ctx, user, code.ID, next.handover(t, newIdentity(t, user), code.ID, devices)), ErrLastDevice)
}

// The wraps of the next upload are kept for the player's own devices and given for that archive
// version only; a device revoked since gets none.
func TestPending(t *testing.T) {
	t.Parallel()
	s, user := newService(t)
	ctx := context.Background()
	id := newIdentity(t, user)

	phone, err := s.AddDevice(ctx, user, id.device(t, "Phone", KindBrowser, "", nil), id.public(t))
	require.NoError(t, err)

	laptop, err := s.AddDevice(ctx, user, id.device(t, "Laptop", KindBrowser, "", nil), nil)
	require.NoError(t, err)

	_, err = s.Pending(ctx, user, 1)
	require.ErrorIs(t, err, ErrNoPending)

	require.ErrorIs(t, s.SetPending(ctx, user, Pending{ArchiveVersion: 1, Wraps: Wraps{"stranger": []byte("w")}}), ErrNoDevice)
	require.NoError(t, s.SetPending(ctx, user, Pending{ArchiveVersion: 3, Wraps: Wraps{phone.ID: []byte("w"), laptop.ID: []byte("v")}}))

	wraps, err := s.Pending(ctx, user, 3)
	require.NoError(t, err)
	assert.Equal(t, Wraps{phone.ID: []byte("w"), laptop.ID: []byte("v")}, wraps)

	_, err = s.Pending(ctx, user, 2)
	require.ErrorIs(t, err, ErrNoPending, "another version")

	require.NoError(t, s.RemoveDevice(ctx, user, laptop.ID, id.handover(t, newIdentity(t, user), laptop.ID, []Device{phone, laptop})))
	wraps, err = s.Pending(ctx, user, 3)
	require.NoError(t, err)
	assert.Equal(t, Wraps{phone.ID: []byte("w")}, wraps)
}

// A device added while a session runs gets the next upload's key from a browser that has it;
// a wrap for another version is left out, and with no session nothing is kept.
func TestAddPendingWrap(t *testing.T) {
	t.Parallel()
	s, user := newService(t)
	ctx := context.Background()
	id := newIdentity(t, user)

	phone, err := s.AddDevice(ctx, user, id.device(t, "Phone", KindBrowser, "", nil), id.public(t))
	require.NoError(t, err)

	require.NoError(t, s.AddPendingWrap(ctx, user, 3, "early", []byte("x")), "no session: nothing to add to")
	p, err := s.CurrentPending(ctx, user)
	require.NoError(t, err)
	assert.Nil(t, p)

	require.NoError(t, s.SetPending(ctx, user, Pending{ArchiveVersion: 3, Wraps: Wraps{phone.ID: []byte("w")}}))

	tv, err := s.AddDevice(ctx, user, id.device(t, "TV", KindBrowser, "", nil), nil)
	require.NoError(t, err)
	require.NoError(t, s.AddPendingWrap(ctx, user, 2, tv.ID, []byte("old")))
	require.NoError(t, s.AddPendingWrap(ctx, user, 3, tv.ID, []byte("t")))

	wraps, err := s.Pending(ctx, user, 3)
	require.NoError(t, err)
	assert.Equal(t, Wraps{phone.ID: []byte("w"), tv.ID: []byte("t")}, wraps)
}

// A key sealed under the login password is a device like the others: sealed, no session, no
// passkey credential.
func TestPasswordDevice(t *testing.T) {
	t.Parallel()
	s, user := newService(t)
	ctx := context.Background()
	id := newIdentity(t, user)

	_, err := s.AddDevice(ctx, user, id.device(t, "Your password", KindPassword, "", []byte("sealed")), id.public(t))
	require.NoError(t, err)

	_, err = s.AddDevice(ctx, user, id.device(t, "No seal", KindPassword, "", nil), nil)
	require.ErrorIs(t, err, ErrBadDevice, "a password key the hub would see")
}
