package grpcapi

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"log/slog"
	"net"
	"os"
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

// fakeAccounts is auth's side of a recovery: alice is user_3, her password's value "pw-value".
type fakeAccounts struct {
	reset    map[int64]string
	notified []string
}

func (f *fakeAccounts) CheckPassword(_ context.Context, id int64, password string) (bool, error) {
	return id == 3 && password == "pw-value", nil
}

func (f *fakeAccounts) NotifyAccount(_ context.Context, _ int64, event, name string) error {
	f.notified = append(f.notified, event+":"+name)
	return nil
}

func (f *fakeAccounts) RecoveryAccount(_ context.Context, email string) (int64, error) {
	if email == "alice@example.com" {
		return 3, nil
	}

	return 0, nil
}

func (f *fakeAccounts) ResetPasswordByRecovery(_ context.Context, id int64, newPassword string) error {
	f.reset[id] = newPassword
	return nil
}

// The recovery file resets a password only with the challenge its key opens and the identity
// key's signature of it and of the new password: a device that holds only the identity key
// cannot. A new recovery device takes the password. An unknown email gets a decoy of the same
// shape.
func TestRecoverAccount(t *testing.T) {
	t.Parallel()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	// Database 14, as TestPlayerKeys; the player here is user_3.
	client, err := redisClient.New(context.Background(), &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: 14,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	ctx := context.Background()
	require.NoError(t, client.Del(ctx, "playerkeys:devices:user_3", "playerkeys:identity:user_3",
		"playerkeys:identity_chain:user_3", "playerkeys:recovery_challenge:user_3"))

	store, err := saves.NewStore(t.TempDir(), 1<<20)
	require.NoError(t, err)

	keys := playerkeys.New(client)
	accounts := &fakeAccounts{reset: map[int64]string{}}
	api := (&hubSignalingAPI{play: play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)}).
		WithPlayerKeys(keys, store).WithRecovery(accounts)

	// Before the recovery device, alice gets a decoy too.
	decoy, err := api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "alice@example.com"})
	require.NoError(t, err)
	assert.NotEqual(t, "user_3", decoy.GetPlayer())

	id := newPlayerIdentity(t)
	recoveryKey, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	pub := recoveryKey.PublicKey().Bytes()
	request := &pb.AddPlayerDeviceRequest{
		Name: "Recovery file", Kind: playerkeys.KindRecovery, PublicKey: pub, SealedPrivate: []byte("sealed"),
		WrappedIdentity: []byte("wrapped identity"), IdentityKey: id.public(t),
		Endorsement: id.sign(t, trust.DeviceMessage("user_3", playerkeys.KindRecovery, "Recovery file", "", pub, "")),
	}
	alice := withCookies("access_token=good3; session_id=s3")

	_, err = api.AddPlayerDevice(alice, request)
	assert.Equal(t, codes.PermissionDenied, status.Code(err), "a logged-in browser alone makes no recovery file")

	request.Password = "pw-value"
	_, err = api.AddPlayerDevice(alice, request)
	require.NoError(t, err)
	assert.Equal(t, []string{"recovery_made:"}, accounts.notified)

	res, err := api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: " Alice@Example.com "})
	require.NoError(t, err)
	assert.Equal(t, "user_3", res.GetPlayer())
	assert.Equal(t, id.public(t), res.GetIdentityKey())
	assert.Equal(t, playerkeys.KindRecovery, res.GetDevice().GetKind())

	open := func(res *pb.RecoveryChallengeResponse) []byte {
		challenge, openErr := trust.UnwrapRecoveryChallenge(recoveryKey, res.GetWrappedChallenge(), "user_3")
		require.NoError(t, openErr)

		return challenge
	}

	const newPassword = "Test0000Password"

	signed := func(challenge []byte, password string) []byte {
		return id.sign(t, trust.RecoveryMessage("user_3", challenge, password))
	}

	reset := func(challenge, signature []byte, password string) codes.Code {
		_, recoverErr := api.RecoverAccount(ctx, &pb.RecoverAccountRequest{
			Email: "alice@example.com", Challenge: challenge, Signature: signature, NewPassword: password,
		})

		return status.Code(recoverErr)
	}

	assert.Equal(t, codes.PermissionDenied, reset(open(res), signed(open(res), "another0password"), newPassword),
		"the signature binds the new password")
	assert.Equal(t, codes.PermissionDenied, reset(open(res), signed(open(res), newPassword), newPassword),
		"a wrong try uses the challenge up")
	assert.Empty(t, accounts.reset)

	res, err = api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "alice@example.com"})
	require.NoError(t, err)

	stranger := newPlayerIdentity(t)
	assert.Equal(t, codes.PermissionDenied,
		reset(open(res), stranger.sign(t, trust.RecoveryMessage("user_3", open(res), newPassword)), newPassword),
		"only the player's identity key")

	res, err = api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "alice@example.com"})
	require.NoError(t, err)
	assert.Equal(t, codes.OK, reset(open(res), signed(open(res), newPassword), newPassword))
	assert.Equal(t, newPassword, accounts.reset[3])
	assert.Equal(t, codes.PermissionDenied, reset(open(res), signed(open(res), newPassword), newPassword),
		"once")

	one, err := api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "nobody@example.com"})
	require.NoError(t, err)
	two, err := api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "nobody@example.com"})
	require.NoError(t, err)
	assert.Equal(t, one.GetPlayer(), two.GetPlayer(), "a decoy stays the same for an email")
	assert.Equal(t, one.GetDevice().GetSealedPrivate(), two.GetDevice().GetSealedPrivate())
	assert.NotEqual(t, one.GetWrappedChallenge(), two.GetWrappedChallenge())
	assert.Len(t, one.GetWrappedChallenge(), len(res.GetWrappedChallenge()), "as long as a real one")
	assert.Len(t, one.GetDevice().GetPublicKey(), trust.DevicePublicKeySize)
	_, err = trust.ParseDevicePublicKey(one.GetDevice().GetPublicKey())
	require.NoError(t, err, "a decoy's key is a valid point")
	_, err = trust.ParseIdentityKey(one.GetIdentityKey())
	require.NoError(t, err)
}
