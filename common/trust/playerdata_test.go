package trust

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seal(t *testing.T, plain, key []byte, v ArchiveVersion) []byte {
	t.Helper()

	var out bytes.Buffer
	require.NoError(t, SealArchive(&out, bytes.NewReader(plain), key, v))

	return out.Bytes()
}

func open(sealed, key []byte, v ArchiveVersion) ([]byte, error) {
	var out bytes.Buffer

	err := OpenArchive(&out, bytes.NewReader(sealed), key, v)

	return out.Bytes(), err
}

// chunks splits a sealed archive into its header and sealed chunks with their length prefixes.
func chunks(t *testing.T, sealed []byte) (header []byte, parts [][]byte) {
	t.Helper()

	header, rest := sealed[:len(archiveMagic)+archiveIDSize], sealed[len(archiveMagic)+archiveIDSize:]
	for len(rest) > 0 {
		size := int(binary.BigEndian.Uint32(rest)) + 4
		parts = append(parts, rest[:size])
		rest = rest[size:]
	}

	return header, parts
}

// An archive of any size comes back as it went in: empty, one chunk, a chunk boundary exactly,
// several chunks.
func TestArchive_RoundTrip(t *testing.T) {
	t.Parallel()

	key, err := NewDataKey()
	require.NoError(t, err)

	v := ArchiveVersion{Player: "user_1", Version: 7}

	for _, size := range []int{0, 1, archiveChunk - 1, archiveChunk, archiveChunk + 1, 3*archiveChunk + 5} {
		plain := make([]byte, size)
		_, _ = rand.Read(plain)

		got, err := open(seal(t, plain, key, v), key, v)
		require.NoError(t, err, size)
		assert.True(t, bytes.Equal(plain, got), "size %d", size)
	}

	// Two seals of one archive with one key differ: the session's uploads share K_d.
	plain := []byte("saves")
	first, second := seal(t, plain, key, v), seal(t, plain, key, v)
	assert.NotEqual(t, first, second)
}

// An archive does not open with another key, for another player or version, nor changed, cut
// off, extended or with its chunks reordered.
func TestArchive_RefusesTampering(t *testing.T) {
	t.Parallel()

	key, err := NewDataKey()
	require.NoError(t, err)

	other, err := NewDataKey()
	require.NoError(t, err)

	v := ArchiveVersion{Player: "user_1", Version: 7}
	plain := make([]byte, 3*archiveChunk+5)
	_, _ = rand.Read(plain)
	sealed := seal(t, plain, key, v)
	header, parts := chunks(t, sealed)
	require.Len(t, parts, 4)

	join := func(ps ...[]byte) []byte { return bytes.Join(append([][]byte{header}, ps...), nil) }

	flipped := bytes.Clone(sealed)
	flipped[len(flipped)-1] ^= 1

	for name, tc := range map[string]struct {
		sealed []byte
		key    []byte
		v      ArchiveVersion
	}{
		"another key":       {sealed, other, v},
		"another player":    {sealed, key, ArchiveVersion{Player: "user_2", Version: 7}},
		"an older version":  {sealed, key, ArchiveVersion{Player: "user_1", Version: 6}},
		"a changed byte":    {flipped, key, v},
		"cut off":           {join(parts[:3]...), key, v},
		"a chunk missing":   {join(parts[0], parts[2], parts[3]), key, v},
		"chunks reordered":  {join(parts[1], parts[0], parts[2], parts[3]), key, v},
		"a chunk added":     {join(append(parts, parts[3])...), key, v},
		"only the header":   {header, key, v},
		"not an archive":    {[]byte("plain tar.gz"), key, v},
		"a chunk too large": {append(bytes.Clone(header), 0xff, 0xff, 0xff, 0xff), key, v},
	} {
		_, err := open(tc.sealed, tc.key, tc.v)
		require.ErrorIs(t, err, ErrArchiveDamaged, name)
	}
}

// A data key wrapped for a device opens only with that device's private key and only for that
// player; any browser of the player wraps it by the device's public key.
func TestDataKeyWrap(t *testing.T) {
	t.Parallel()

	device, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	public, err := ParseDevicePublicKey(device.PublicKey().Bytes())
	require.NoError(t, err)

	dataKey, err := NewDataKey()
	require.NoError(t, err)

	wrapped, err := WrapDataKey(public, dataKey, "user_1")
	require.NoError(t, err)

	got, err := UnwrapDataKey(device, wrapped, "user_1")
	require.NoError(t, err)
	assert.Equal(t, dataKey, got)

	other, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	_, err = UnwrapDataKey(other, wrapped, "user_1")
	require.ErrorIs(t, err, ErrKeyWrapDamaged, "another device")

	_, err = UnwrapDataKey(device, wrapped, "user_2")
	require.ErrorIs(t, err, ErrKeyWrapDamaged, "another player")

	_, err = UnwrapDataKey(device, wrapped[:70], "user_1")
	require.ErrorIs(t, err, ErrKeyWrapDamaged, "cut off")

	_, err = ParseDevicePublicKey([]byte("short"))
	require.Error(t, err)
}

// A device signed by the player's identity key passes, in WebCrypto's r‖s form; another key's
// signature, another device or player, or a revocation's signature for a device's does not.
func TestIdentitySignature(t *testing.T) {
	t.Parallel()

	identity, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	public, err := identity.PublicKey.ECDH()
	require.NoError(t, err)

	pinned, err := ParseIdentityKey(public.Bytes())
	require.NoError(t, err)

	device := make([]byte, DevicePublicKeySize)
	device[0] = 4
	message := DeviceMessage("user_1", "browser", "Phone", "", device, "")

	sign := func(key *ecdsa.PrivateKey, m []byte) []byte {
		digest := sha256.Sum256(m)
		r, s, signErr := ecdsa.Sign(rand.Reader, key, digest[:])
		require.NoError(t, signErr)

		return append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	}

	sig := sign(identity, message)
	assert.True(t, VerifyIdentitySignature(pinned, message, sig))

	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	assert.False(t, VerifyIdentitySignature(pinned, message, sign(other, message)), "another key")
	assert.False(t, VerifyIdentitySignature(pinned, DeviceMessage("user_2", "browser", "Phone", "", device, ""), sig), "another player")
	assert.False(t, VerifyIdentitySignature(pinned, DeviceMessage("user_1", "passkey", "Phone", "", device, "c"), sig), "another device")
	assert.False(t, VerifyIdentitySignature(pinned, DeviceMessage("user_1", "browser", "Laptop", "", device, ""), sig), "another name")
	assert.False(t, VerifyIdentitySignature(pinned, DeviceMessage("user_1", "browser", "Phone", "session-2", device, ""), sig), "another session")
	assert.False(t, VerifyIdentitySignature(pinned, RevokeMessage("user_1", "id", public.Bytes()), sig), "not a revocation")
	assert.False(t, VerifyIdentitySignature(pinned, message, sig[:63]), "cut off")

	_, err = ParseIdentityKey([]byte("short"))
	require.Error(t, err)
}

// The browser builds the same recovery message (frontend/src/entities/keys/lib/crypto.test.ts).
func TestRecoveryMessage(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "cGl4ZWwtY2xvdWQgcmVjb3ZlcnkgdjEAdXNlcl8xAAECAwBhYmM=",
		base64.StdEncoding.EncodeToString(RecoveryMessage("user_1", []byte{1, 2, 3}, "abc")))
}

// A recovery challenge opens only with the recovery device's key, and never as a data key.
func TestRecoveryChallengeWrap(t *testing.T) {
	t.Parallel()

	device, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	other, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	challenge := bytes.Repeat([]byte{7}, 32)
	wrapped, err := WrapRecoveryChallenge(device.PublicKey(), challenge, "user_1")
	require.NoError(t, err)

	opened, err := UnwrapRecoveryChallenge(device, wrapped, "user_1")
	require.NoError(t, err)
	assert.Equal(t, challenge, opened)

	_, err = UnwrapRecoveryChallenge(other, wrapped, "user_1")
	require.ErrorIs(t, err, ErrKeyWrapDamaged)
	_, err = UnwrapRecoveryChallenge(device, wrapped, "user_2")
	require.ErrorIs(t, err, ErrKeyWrapDamaged, "bound to the player")
	_, err = UnwrapDataKey(device, wrapped, "user_1")
	require.ErrorIs(t, err, ErrKeyWrapDamaged, "not a data key")
}
