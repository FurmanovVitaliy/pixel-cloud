package enroll

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unique is a value no other run of the tests has used: the database is not emptied.
func unique(prefix string) string {
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)

	return prefix + hex.EncodeToString(raw)
}

// A player's code lets one station in, once; it waits for the owner, who accepts or bans it. The
// hub finds an accepted station's certificate and owner, and a banned one, by its tunnel address.
func TestEnroll_AStationComesAndTheOwnerDecides(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newService(t)
	at := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }

	code, expires, err := s.CreateCode(ctx, 7, "alice")
	require.NoError(t, err)
	assert.Len(t, code, 16)
	assert.Equal(t, at.Add(CodeTTL), expires)

	name, token := unique("pc-"), unique("token-")
	keys := Keys{WireGuard: unique("wg-"), Identity: unique("id-"), DTLSFingerprint: "fp"}
	require.NoError(t, s.Enroll(ctx, code, name, keys, token, "198.51.100.1"))
	require.ErrorIs(t, s.Enroll(ctx, code, unique("pc-"), Keys{WireGuard: unique("wg-"), Identity: unique("id-")}, unique("t-"), ""), ErrBadCode, "spent")

	st, err := s.Status(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, Station{
		ID: hash(token)[:16], Name: name, UserID: 7, Username: "alice", WireGuardKey: keys.WireGuard,
		IdentityKey: keys.Identity, DTLSFingerprint: "fp", IP: "198.51.100.1", EnrolledAt: at, State: StatePending,
	}, st)

	// A second station of the same name, WireGuard key or identity key does not come.
	for _, other := range []struct {
		name string
		keys Keys
	}{
		{name, Keys{WireGuard: unique("wg-"), Identity: unique("id-")}},
		{unique("pc-"), Keys{WireGuard: keys.WireGuard, Identity: unique("id-")}},
		{unique("pc-"), Keys{WireGuard: unique("wg-"), Identity: keys.Identity}},
	} {
		again, _, codeErr := s.CreateCode(ctx, 8, "bob")
		require.NoError(t, codeErr)
		require.ErrorIs(t, s.Enroll(ctx, again, other.name, other.keys, unique("t-"), ""), ErrNameTaken)
	}

	address := "10.8." + hex.EncodeToString([]byte(name[3:5]))
	cert, err := s.CertAt(ctx, address)
	require.NoError(t, err)
	assert.Nil(t, cert, "not accepted yet")

	owner, err := s.OwnerAt(ctx, address)
	require.NoError(t, err)
	assert.Zero(t, owner)

	require.NoError(t, s.Accept(ctx, st.ID, Tunnel{Address: address}, []byte("cert")))
	require.ErrorIs(t, s.Accept(ctx, st.ID, Tunnel{}, nil), ErrNotPending)
	require.ErrorIs(t, s.Accept(ctx, "test-none", Tunnel{}, nil), ErrUnknown)

	cert, err = s.CertAt(ctx, address)
	require.NoError(t, err)
	assert.Equal(t, []byte("cert"), cert)

	owner, err = s.OwnerAt(ctx, address)
	require.NoError(t, err)
	assert.Equal(t, int64(7), owner)

	banned, err := s.BannedAt(ctx, address)
	require.NoError(t, err)
	assert.False(t, banned)

	_, err = s.Ban(ctx, st.ID)
	require.NoError(t, err)

	banned, err = s.BannedAt(ctx, address)
	require.NoError(t, err)
	assert.True(t, banned)

	_, err = s.Ban(ctx, "test-none")
	require.ErrorIs(t, err, ErrUnknown)

	_, err = s.Status(ctx, unique("token-"))
	require.ErrorIs(t, err, ErrUnknown)
}

// A record that does not read is an error, a station id without a record is left out of the list,
// and a code that does not read is not spent into a station.
func TestEnroll_DamagedRecords(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newService(t)

	id := unique("test-")
	require.NoError(t, s.client.Set(ctx, stationKey+id, "not json", time.Minute))
	_, err := s.get(ctx, id)
	require.ErrorIs(t, err, ErrStorageFailed)

	missing := unique("test-")
	require.NoError(t, s.client.SAdd(ctx, stationsKey, missing))
	all, err := s.List(ctx)
	require.NoError(t, err)

	for _, st := range all {
		assert.NotEqual(t, missing, st.ID)
	}

	require.NoError(t, s.client.SRem(ctx, stationsKey, missing))

	code := unique("code-")
	require.NoError(t, s.client.Set(ctx, codeKey+hash(code), "not json", time.Minute))
	require.ErrorIs(t, s.Enroll(ctx, code, unique("pc-"), Keys{}, unique("t-"), ""), ErrStorageFailed)
}

// The list is the oldest first, and a station in it whose record does not read fails it. The test
// has database 0 to itself for its enrollment keys (the stats test uses other keys there).
func TestList_OrderAndDamage(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newServiceIn(t, 0)

	ids, err := s.client.SMembers(ctx, stationsKey)
	require.NoError(t, err)

	for _, id := range ids {
		require.NoError(t, s.client.Del(ctx, stationKey+id))
		require.NoError(t, s.client.SRem(ctx, stationsKey, id))
	}

	now := time.Now().UTC().Truncate(time.Second)
	for i, id := range []string{"newer", "older"} {
		require.NoError(t, s.put(ctx, Station{ID: id, EnrolledAt: now.Add(-time.Duration(i) * time.Hour)}))
		require.NoError(t, s.client.SAdd(ctx, stationsKey, id))
	}

	all, err := s.List(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, "older", all[0].ID)

	require.NoError(t, s.client.Set(ctx, stationKey+"older", "not json", 0))
	_, err = s.List(ctx)
	require.ErrorIs(t, err, ErrStorageFailed)
}

// With Redis down nothing is answered from nothing: every call fails.
func TestEnroll_RedisDown(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := newService(t)
	require.NoError(t, s.client.Close())

	_, _, err := s.CreateCode(ctx, 1, "a")
	require.ErrorIs(t, err, ErrStorageFailed)
	require.ErrorIs(t, s.Enroll(ctx, "code", "n", Keys{}, "t", ""), ErrStorageFailed)

	_, err = s.Status(ctx, "t")
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = s.List(ctx)
	require.ErrorIs(t, err, ErrStorageFailed)

	_, err = s.CertAt(ctx, "a")
	require.Error(t, err)

	_, err = s.OwnerAt(ctx, "a")
	require.Error(t, err)

	_, err = s.BannedAt(ctx, "a")
	require.Error(t, err)

	require.ErrorIs(t, s.put(ctx, Station{ID: "x"}), ErrStorageFailed)
	require.ErrorIs(t, s.Accept(ctx, "x", Tunnel{}, nil), ErrStorageFailed)
}
