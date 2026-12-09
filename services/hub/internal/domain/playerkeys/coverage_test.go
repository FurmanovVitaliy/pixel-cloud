package playerkeys

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failRedis struct {
	redisClient.RedisClient
	failGetKey string
	failSetKey string
	failPipe   bool
}

func (f *failRedis) Get(ctx context.Context, key string) (string, error) {
	if f.failGetKey != "" && strings.HasPrefix(key, f.failGetKey) {
		return "", errors.New("redis get error")
	}

	return f.RedisClient.Get(ctx, key)
}

func (f *failRedis) Set(ctx context.Context, key string, value any, expiration time.Duration) error {
	if f.failSetKey != "" && strings.HasPrefix(key, f.failSetKey) {
		return errors.New("redis set error")
	}

	return f.RedisClient.Set(ctx, key, value, expiration)
}

func (f *failRedis) TxPipelined(ctx context.Context, fn func(pipe redis.Pipeliner) error) ([]redis.Cmder, error) {
	if f.failPipe {
		return nil, errors.New("redis pipe error")
	}

	return f.RedisClient.TxPipelined(ctx, fn)
}

func newRawClient(t *testing.T) (redisClient.RedisClient, string) {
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

	return client, "user_cov_" + hex.EncodeToString(raw)
}

func TestPlayerKeys_ValidationRecoveryAndDiscard(t *testing.T) {
	t.Parallel()

	client, user := newRawClient(t)
	s := New(client)
	ctx := context.Background()
	id := newIdentity(t, user)
	sealed := []byte("sealed")

	// Chain before any device is nil, nil
	ch, err := s.Chain(ctx, user)
	require.NoError(t, err)
	assert.Nil(t, ch)

	// Device with invalid public key bytes
	badPub := id.device(t, "Phone", KindPasskey, "cred", sealed)
	badPub.PublicKey = []byte("not-a-p256-key")
	_, err = s.AddDevice(ctx, user, badPub, id.public(t))
	require.ErrorIs(t, err, ErrBadDevice)

	// Add first device, then Discard on single device fails with ErrLastDevice
	d1, err := s.AddDevice(ctx, user, id.device(t, "D1", KindPasskey, "c1", sealed), id.public(t))
	require.NoError(t, err)
	require.ErrorIs(t, s.Discard(ctx, user, "unknown"), ErrNoDevice)
	require.ErrorIs(t, s.Discard(ctx, user, d1.ID), ErrLastDevice)

	// Add second device, then Discard removes it
	d2, err := s.AddDevice(ctx, user, id.device(t, "D2", KindRecovery, "", sealed), nil)
	require.NoError(t, err)
	require.NoError(t, s.Discard(ctx, user, d2.ID))

	// RemoveDevice edge cases: unknown device, and bad reendorsement
	d2, err = s.AddDevice(ctx, user, id.device(t, "D2", KindRecovery, "", sealed), nil)
	require.NoError(t, err)
	next := newIdentity(t, user)
	hUnknown := id.handover(t, next, "missing-id", []Device{d1, d2})
	require.ErrorIs(t, s.RemoveDevice(ctx, user, "missing-id", hUnknown), ErrNoDevice)

	hBadRe := id.handover(t, next, d2.ID, []Device{d1, d2})
	hBadRe.Devices[d1.ID] = Reendorsement{Endorsement: []byte("bad"), WrappedIdentity: nil}
	require.ErrorIs(t, s.RemoveDevice(ctx, user, d2.ID, hBadRe), ErrNotSigned)

	// SetPending with empty wraps / zero version
	require.ErrorIs(t, s.SetPending(ctx, user, Pending{ArchiveVersion: 0}), ErrBadDevice)

	// AddPendingWrap when stored pending has nil Wraps
	require.NoError(t, client.Set(ctx, pendingKey+user, `{"archive_version":7}`, time.Minute))
	require.NoError(t, s.AddPendingWrap(ctx, user, 7, d1.ID, []byte("w1")))

	// Pending when stored wraps only name revoked/unknown devices -> ErrNoPending
	require.NoError(t, client.Set(ctx, pendingKey+user, `{"archive_version":8,"wraps":{"revoked":"eA=="}}`, time.Minute))
	_, err = s.Pending(ctx, user, 8)
	require.ErrorIs(t, err, ErrNoPending)

	// AddSteamSignInWrap when stored sign-in has nil Wraps
	require.NoError(t, client.Set(ctx, steamKey+user, `{"version":3,"sealed":"eA=="}`, 0))
	require.NoError(t, s.AddSteamSignInWrap(ctx, user, 3, d1.ID, []byte("sw")))

	// Recovery challenge lifecycle
	chal, err := s.NewRecoveryChallenge(ctx, user)
	require.NoError(t, err)
	require.Len(t, chal, RecoveryChallengeSize)
	require.NoError(t, s.TakeRecoveryChallenge(ctx, user, chal))
	require.ErrorIs(t, s.TakeRecoveryChallenge(ctx, user, chal), ErrNoChallenge, "spent after one use")

	// Fill up to maxDevices (currently 2 devices: d1, d2) -> 17th fails with ErrTooManyDevice
	for i := 3; i <= maxDevices; i++ {
		_, addErr := s.AddDevice(ctx, user, id.device(t, fmt.Sprintf("D%d", i), KindRecovery, "", sealed), nil)
		require.NoError(t, addErr)
	}

	_, err = s.AddDevice(ctx, user, id.device(t, "Overflow", KindRecovery, "", sealed), nil)
	require.ErrorIs(t, err, ErrTooManyDevice)

	// If identity key disappears while devices > 0, AddDevice refuses with ErrNotSigned
	require.NoError(t, client.Del(ctx, identityKey+user))
	_, err = s.AddDevice(ctx, user, id.device(t, "NoIdent", KindRecovery, "", sealed), nil)
	require.ErrorIs(t, err, ErrNotSigned)
}

func TestPlayerKeys_StorageAndCorruptJSONErrors(t *testing.T) {
	t.Parallel()

	client, user := newRawClient(t)
	ctx := context.Background()
	id := newIdentity(t, user)
	sealed := []byte("sealed")

	// Seed a valid user with 2 devices for failure-injection checks
	baseSvc := New(client)
	d1, err := baseSvc.AddDevice(ctx, user, id.device(t, "D1", KindPasskey, "c1", sealed), id.public(t))
	require.NoError(t, err)
	d2, err := baseSvc.AddDevice(ctx, user, id.device(t, "D2", KindRecovery, "", sealed), nil)
	require.NoError(t, err)
	require.NoError(t, baseSvc.SetPending(ctx, user, Pending{ArchiveVersion: 1, Wraps: Wraps{d1.ID: []byte("w")}}))
	require.NoError(t, baseSvc.SetSteamSignIn(ctx, user, SteamSignIn{Version: 1, Sealed: []byte("s"), Wraps: Wraps{d1.ID: []byte("w")}}))

	// Get failures by prefix
	_, err = New(&failRedis{RedisClient: client, failGetKey: identityKey}).Identity(ctx, user)
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = New(&failRedis{RedisClient: client, failGetKey: devicesKey}).Devices(ctx, user)
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = New(&failRedis{RedisClient: client, failGetKey: chainKey}).Chain(ctx, user)
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = New(&failRedis{RedisClient: client, failGetKey: pendingKey}).CurrentPending(ctx, user)
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = New(&failRedis{RedisClient: client, failGetKey: pendingKey}).Pending(ctx, user, 1)
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = New(&failRedis{RedisClient: client, failGetKey: devicesKey}).Pending(ctx, user, 1)
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = New(&failRedis{RedisClient: client, failGetKey: devicesKey}).AddDevice(ctx, user, id.device(t, "D3", KindRecovery, "", sealed), nil)
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = New(&failRedis{RedisClient: client, failGetKey: identityKey}).AddDevice(ctx, user, id.device(t, "D3", KindRecovery, "", sealed), nil)
	require.ErrorIs(t, err, ErrStorageFailed)

	err = New(&failRedis{RedisClient: client, failGetKey: devicesKey}).Discard(ctx, user, d2.ID)
	require.ErrorIs(t, err, ErrStorageFailed)

	require.ErrorIs(t, New(&failRedis{RedisClient: client, failGetKey: devicesKey}).SetPending(ctx, user, Pending{ArchiveVersion: 2, Wraps: Wraps{d1.ID: []byte("w")}}), ErrStorageFailed)

	next := newIdentity(t, user)
	ho := id.handover(t, next, d2.ID, []Device{d1, d2})
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failGetKey: identityKey}).RemoveDevice(ctx, user, d2.ID, ho), ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failGetKey: devicesKey}).RemoveDevice(ctx, user, d2.ID, ho), ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failGetKey: chainKey}).RemoveDevice(ctx, user, d2.ID, ho), ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failPipe: true}).RemoveDevice(ctx, user, d2.ID, ho), ErrStorageFailed)

	// Steam Get/Set failures
	_, err = New(&failRedis{RedisClient: client, failGetKey: steamKey}).SteamSignIn(ctx, user)
	require.ErrorIs(t, err, ErrStorageFailed)
	_, err = New(&failRedis{RedisClient: client, failGetKey: devicesKey}).SteamSignIn(ctx, user)
	require.ErrorIs(t, err, ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failGetKey: devicesKey}).SetSteamSignIn(ctx, user, SteamSignIn{Version: 2, Sealed: []byte("s"), Wraps: Wraps{d1.ID: []byte("w")}}), ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failGetKey: steamKey}).SetSteamSignIn(ctx, user, SteamSignIn{Version: 2, Sealed: []byte("s"), Wraps: Wraps{d1.ID: []byte("w")}}), ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failSetKey: steamKey}).SetSteamSignIn(ctx, user, SteamSignIn{Version: 2, Sealed: []byte("s"), Wraps: Wraps{d1.ID: []byte("w")}}), ErrStorageFailed)

	// Set & pipeline failures
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failSetKey: devicesKey}).Discard(ctx, user, d2.ID), ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failSetKey: pendingKey}).SetPending(ctx, user, Pending{ArchiveVersion: 2, Wraps: Wraps{d1.ID: []byte("w")}}), ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failSetKey: pendingKey}).AddPendingWrap(ctx, user, 1, d2.ID, []byte("w2")), ErrStorageFailed)
	_, err = New(&failRedis{RedisClient: client, failSetKey: recoveryKey}).NewRecoveryChallenge(ctx, user)
	require.ErrorIs(t, err, ErrStorageFailed)
	require.ErrorIs(t, New(&failRedis{RedisClient: client, failPipe: true}).TakeRecoveryChallenge(ctx, user, make([]byte, RecoveryChallengeSize)), ErrStorageFailed)

	// First device pipeline failure on fresh user
	freshUser := user + "_fresh"
	freshID := newIdentity(t, freshUser)
	_, err = New(&failRedis{RedisClient: client, failPipe: true}).AddDevice(ctx, freshUser, freshID.device(t, "D1", KindPasskey, "c1", sealed), freshID.public(t))
	require.ErrorIs(t, err, ErrStorageFailed)

	// Corrupt JSON in Redis for devices, chain, pending, steam
	corruptUser := user + "_corrupt"
	require.NoError(t, client.Set(ctx, devicesKey+corruptUser, "{bad", 0))
	require.NoError(t, client.Set(ctx, chainKey+corruptUser, "{bad", 0))
	require.NoError(t, client.Set(ctx, pendingKey+corruptUser, "{bad", 0))
	require.NoError(t, client.Set(ctx, steamKey+corruptUser, "{bad", 0))

	_, err = baseSvc.Devices(ctx, corruptUser)
	require.ErrorIs(t, err, ErrStorageFailed)
	_, err = baseSvc.Chain(ctx, corruptUser)
	require.ErrorIs(t, err, ErrStorageFailed)
	_, err = baseSvc.CurrentPending(ctx, corruptUser)
	require.ErrorIs(t, err, ErrStorageFailed)
	_, err = baseSvc.Pending(ctx, corruptUser, 1)
	require.ErrorIs(t, err, ErrStorageFailed)
	_, err = baseSvc.SteamSignIn(ctx, corruptUser)
	require.ErrorIs(t, err, ErrStorageFailed)
}
