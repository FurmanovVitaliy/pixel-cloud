package grpcapi

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"log/slog"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/playerkeys"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// playerIdentity signs a player's devices and revocations as their browser does (r‖s).
type playerIdentity struct{ key *ecdsa.PrivateKey }

func newPlayerIdentity(t *testing.T) playerIdentity {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	return playerIdentity{key: key}
}

func (id playerIdentity) public(t *testing.T) []byte {
	t.Helper()

	pub, err := id.key.PublicKey.ECDH()
	require.NoError(t, err)

	return pub.Bytes()
}

func (id playerIdentity) sign(t *testing.T, message []byte) []byte {
	t.Helper()

	digest := sha256.Sum256(message)
	r, s, err := ecdsa.Sign(rand.Reader, id.key, digest[:])
	require.NoError(t, err)

	return append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
}

// browserOn is a request for a browser's device of user_1. signed is the session the
// endorsement covers; named is the session the request asks to be tied to.
func (id playerIdentity) browserOn(t *testing.T, name, signed, named string) *pb.AddPlayerDeviceRequest {
	t.Helper()

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	pub := key.PublicKey().Bytes()

	return &pb.AddPlayerDeviceRequest{
		Name: name, Kind: "browser", PublicKey: pub, WrappedIdentity: []byte("wrapped identity"),
		Endorsement: id.sign(t, trust.DeviceMessage("user_1", "browser", name, signed, pub, "")),
		SessionId:   named,
	}
}

// browserDevice is a request that names a session it was not signed for. The hub keeps the
// login the request came in on.
func (id playerIdentity) browserDevice(t *testing.T, name string) *pb.AddPlayerDeviceRequest {
	t.Helper()
	return id.browserOn(t, name, "s", "forged")
}

// The player's browser keeps its devices, signed by the player's identity key, and gives the
// wraps of each upload; a sealed copy keeps them, a new device gets a wrap of it, a revoked one
// loses its wraps, the last one stays.
func TestPlayerKeys(t *testing.T) {
	t.Parallel()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	// Database 14: the policy tests empty 15. The player is user_1; this is the only
	// test of it there.
	client, err := redisClient.New(context.Background(), &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: 14,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	require.NoError(t, client.Del(context.Background(), "playerkeys:devices:user_1", "playerkeys:pending:user_1", "playerkeys:identity:user_1", "playerkeys:devices:user_2", "playerkeys:steam:user_1"))

	store, err := saves.NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)

	keys := playerkeys.New(client)
	// "s" is the cookie login. "tv-session" is another live login of the same player.
	// "forged" and "dead" are not, so a request that names them keeps the cookie login.
	api := (&hubSignalingAPI{play: play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{alive: map[string]bool{
		"s": true, "tv-session": true,
	}}, nil)}).WithPlayerKeys(keys, store)
	ctx := withCookies("access_token=good; session_id=s")

	_, err = api.PlayerKeys(withCookies("access_token=bad; session_id=s"), &pb.PlayerKeysRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	res, err := api.PlayerKeys(ctx, &pb.PlayerKeysRequest{})
	require.NoError(t, err)
	assert.Empty(t, res.GetDevices())
	assert.Nil(t, res.GetArchive(), "no copy yet")

	id := newPlayerIdentity(t)
	first := id.browserDevice(t, "Phone")
	first.IdentityKey = id.public(t)
	phone, err := api.AddPlayerDevice(ctx, first)
	require.NoError(t, err)

	res, err = api.PlayerKeys(ctx, &pb.PlayerKeysRequest{})
	require.NoError(t, err)
	assert.Equal(t, id.public(t), res.GetIdentityKey(), "the browsers pin it")
	assert.Equal(t, "user_1", res.GetPlayer(), "the name the keys are bound to")
	assert.Equal(t, "s", res.GetDevices()[0].GetSessionId(), "the login's session, not the one the request named")

	tv, err := api.AddPlayerDevice(ctx, id.browserOn(t, "TV", "tv-session", "tv-session"))
	require.NoError(t, err)
	assert.Equal(t, "tv-session", tv.GetSessionId(), "another live login of this player, the one the key was signed for")

	_, err = api.AddPlayerDevice(ctx, id.browserOn(t, "Dead", "dead", "dead"))
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "a session that is not alive is not what the key was signed for")

	// A station's plain upload of a player with keys is refused; one of a player without keys
	// still goes, until the player's first login makes them.
	stations := &hubStationAPI{keys: keys}
	_, err = stations.uploadKeys(context.Background(), &pb.SavesChunk{User: "user_1"})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
	plain, err := stations.uploadKeys(context.Background(), &pb.SavesChunk{User: "user_2"})
	require.NoError(t, err)
	assert.Nil(t, plain)

	stranger := newPlayerIdentity(t).browserDevice(t, "Thief")
	_, err = api.AddPlayerDevice(ctx, stranger)
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "a device the player's identity key did not sign")

	_, err = api.SetNextArchiveKeys(ctx, &pb.SetNextArchiveKeysRequest{ArchiveVersion: 1, Wraps: map[string][]byte{"stranger": []byte("w")}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "a wrap of no device of the player")

	_, err = api.SetNextArchiveKeys(ctx, &pb.SetNextArchiveKeysRequest{ArchiveVersion: 1, Wraps: map[string][]byte{phone.GetId(): []byte("w1")}})
	require.NoError(t, err)

	// The station's upload of version 1: the hub keeps the browser's wraps with it.
	wraps, err := keys.Pending(context.Background(), "user_1", 1)
	require.NoError(t, err)
	copyVersion, err := store.PutSealed("user_1", strings.NewReader("sealed"), &saves.ArchiveKeys{ArchiveVersion: 1, Wraps: wraps})
	require.NoError(t, err)

	res, err = api.PlayerKeys(ctx, &pb.PlayerKeysRequest{})
	require.NoError(t, err)
	require.True(t, res.GetArchive().GetSealed())
	assert.Equal(t, uint64(1), res.GetArchive().GetArchiveVersion())
	assert.Equal(t, map[string][]byte{phone.GetId(): []byte("w1")}, res.GetArchive().GetWraps())

	_, err = api.SetNextArchiveKeys(ctx, &pb.SetNextArchiveKeysRequest{ArchiveVersion: 1, Wraps: map[string][]byte{phone.GetId(): []byte("w")}})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err), "not newer than the copy")

	// The Steam sign-in: kept only newer, of the player's devices.
	assert.Nil(t, res.GetSteamSignIn(), "none until a trusted station's browser gives one")

	_, err = api.SetSteamSignIn(ctx, &pb.SetSteamSignInRequest{Version: 1, Sealed: make([]byte, 40), Wraps: map[string][]byte{"stranger": []byte("w")}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "a wrap of no device of the player")
	_, err = api.SetSteamSignIn(ctx, &pb.SetSteamSignInRequest{Version: 2, Sealed: make([]byte, 40), Wraps: map[string][]byte{phone.GetId(): []byte("s1")}})
	require.NoError(t, err)
	_, err = api.SetSteamSignIn(ctx, &pb.SetSteamSignInRequest{Version: 2, Sealed: make([]byte, 40), Wraps: map[string][]byte{phone.GetId(): []byte("s1")}})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err), "not newer than the hub's")

	second := id.browserDevice(t, "Laptop")
	second.SteamSignInVersion, second.SteamSignInWrap = 2, []byte("s2")
	_, err = api.AddPlayerDevice(ctx, second)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err), "a sealed copy needs a wrap for the new device")

	second.CopyVersion, second.Wrap = copyVersion, []byte("w2")
	laptop, err := api.AddPlayerDevice(ctx, second)
	require.NoError(t, err)

	res, err = api.PlayerKeys(ctx, &pb.PlayerKeysRequest{})
	require.NoError(t, err)
	assert.Len(t, res.GetDevices(), 3, "Phone, TV and Laptop")
	assert.Equal(t, map[string][]byte{phone.GetId(): []byte("w1"), laptop.GetId(): []byte("w2")}, res.GetArchive().GetWraps())
	assert.Equal(t, uint64(2), res.GetSteamSignIn().GetVersion())
	assert.Equal(t, map[string][]byte{phone.GetId(): []byte("s1"), laptop.GetId(): []byte("s2")}, res.GetSteamSignIn().GetWraps())

	next := newPlayerIdentity(t)
	revoke := &pb.RemovePlayerDeviceRequest{
		Id: phone.GetId(), Signature: make([]byte, 64), NewIdentityKey: next.public(t),
		Devices: map[string]*pb.Reendorsement{
			laptop.GetId(): {
				Endorsement:     next.sign(t, trust.DeviceMessage("user_1", "browser", "Laptop", "s", laptop.GetPublicKey(), "")),
				WrappedIdentity: []byte("wrapped new identity"),
			},
			tv.GetId(): {
				Endorsement:     next.sign(t, trust.DeviceMessage("user_1", "browser", "TV", "tv-session", tv.GetPublicKey(), "")),
				WrappedIdentity: []byte("wrapped new identity"),
			},
		},
	}
	_, err = api.RemovePlayerDevice(ctx, revoke)
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "a revocation the identity key did not sign")

	revoke.Signature = id.sign(t, trust.RevokeMessage("user_1", phone.GetId(), next.public(t)))
	_, err = api.RemovePlayerDevice(ctx, revoke)
	require.NoError(t, err)

	res, err = api.PlayerKeys(ctx, &pb.PlayerKeysRequest{})
	require.NoError(t, err)
	assert.Equal(t, map[string][]byte{laptop.GetId(): []byte("w2")}, res.GetArchive().GetWraps(), "the revoked device's wrap is gone")
	assert.Equal(t, map[string][]byte{laptop.GetId(): []byte("s2")}, res.GetSteamSignIn().GetWraps(), "and its sign-in wrap")

	assert.Equal(t, next.public(t), res.GetIdentityKey())
	assert.Len(t, res.GetIdentityChain(), 2, "the browsers follow the handover")

	// The TV goes too, so the Laptop is the last device.
	third := newPlayerIdentity(t)
	_, err = api.RemovePlayerDevice(ctx, &pb.RemovePlayerDeviceRequest{
		Id: tv.GetId(), Signature: next.sign(t, trust.RevokeMessage("user_1", tv.GetId(), third.public(t))), NewIdentityKey: third.public(t),
		Devices: map[string]*pb.Reendorsement{laptop.GetId(): {
			Endorsement:     third.sign(t, trust.DeviceMessage("user_1", "browser", "Laptop", "s", laptop.GetPublicKey(), "")),
			WrappedIdentity: []byte("wrapped third identity"),
		}},
	})
	require.NoError(t, err)

	last := newPlayerIdentity(t)
	_, err = api.RemovePlayerDevice(ctx, &pb.RemovePlayerDeviceRequest{
		Id: laptop.GetId(), Signature: third.sign(t, trust.RevokeMessage("user_1", laptop.GetId(), last.public(t))), NewIdentityKey: last.public(t),
		Devices: map[string]*pb.Reendorsement{"none": {Endorsement: make([]byte, 64), WrappedIdentity: []byte("w")}},
	})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err), "the last device stays")
}
