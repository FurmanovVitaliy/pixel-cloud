package enroll

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"os"
	"testing"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/stretchr/testify/require"
)

// newService uses database 13 of the test Redis, apart from the ones other tests use, and does
// not empty it: each test has stations of its own.
func newService(t *testing.T) *Service {
	t.Helper()

	return newServiceIn(t, 13)
}

// newServiceIn is the enrollment over database db of the test Redis.
func newServiceIn(t *testing.T, db int) *Service {
	t.Helper()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	client, err := redisClient.New(context.Background(), &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: db,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 2,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	return New(client)
}

// The owner signs an accepted station's certificate again to trust it with the Steam sign-in;
// a station that is not accepted has no certificate to replace.
func TestCertify(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newService(t)

	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	id := "test-" + hex.EncodeToString(raw)
	require.NoError(t, s.put(ctx, Station{ID: id, Name: id, State: StatePending}))

	require.ErrorIs(t, s.Certify(ctx, id, []byte("cert")), ErrNotAccepted, "a waiting station")
	require.ErrorIs(t, s.Certify(ctx, "test-none", []byte("cert")), ErrUnknown)

	require.NoError(t, s.Accept(ctx, id, Tunnel{Address: "192.0.2.77"}, []byte("first")))
	require.NoError(t, s.Certify(ctx, id, []byte("trusted")))

	st, err := s.get(ctx, id)
	require.NoError(t, err)
	require.Equal(t, StateAccepted, st.State)
	require.Equal(t, []byte("trusted"), st.StationCert)
	require.Equal(t, "192.0.2.77", st.Tunnel.Address, "the tunnel stays")
}

// Only a banned station's record goes; it leaves the list.
func TestForget(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newService(t)

	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	id := "test-" + hex.EncodeToString(raw)
	require.NoError(t, s.put(ctx, Station{ID: id, Name: id, State: StateAccepted}))
	require.NoError(t, s.client.SAdd(ctx, stationsKey, id))

	require.ErrorIs(t, s.Forget(ctx, id), ErrNotBanned, "an accepted station")
	require.ErrorIs(t, s.Forget(ctx, "test-none"), ErrUnknown)

	_, err := s.Ban(ctx, id)
	require.NoError(t, err)
	require.NoError(t, s.Forget(ctx, id))

	_, err = s.get(ctx, id)
	require.ErrorIs(t, err, ErrUnknown)

	all, err := s.List(ctx)
	require.NoError(t, err)

	for _, st := range all {
		require.NotEqual(t, id, st.ID)
	}
}
