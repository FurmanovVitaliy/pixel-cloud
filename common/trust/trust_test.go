package trust

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A key passes only as wg prints it: the base64 decoder skips line breaks, which would carry
// lines of the station's choosing into the VPS's wg-quick configuration.
func TestCheckWireGuardKey(t *testing.T) {
	t.Parallel()

	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	require.NoError(t, CheckWireGuardKey(key))

	for _, bad := range []string{
		key[:20] + "\n" + key[20:],
		key[:20] + "\r\nPostUp" + key[26:],
		key[:43] + "\n=",
		key + "\n",
		base64.StdEncoding.EncodeToString(make([]byte, 31)),
		"",
	} {
		require.Error(t, CheckWireGuardKey(bad), "%q", bad)
	}
}

// An image passes only pinned and without a way out of the registry's directory.
func TestCheckPinned(t *testing.T) {
	t.Parallel()

	digest := "@sha256:" + strings.Repeat("ab", 32)
	for _, good := range []string{"registry.example.com:5000/pixel-cloud/session" + digest, "registry.local/a/b" + digest, "ubuntu" + digest} {
		require.NoError(t, CheckPinned(good), good)
	}

	for _, bad := range []string{
		"registry.example.com:5000/pixel-cloud/session:latest",
		"../x" + digest,
		"../../etc/x" + digest,
		"registry.example.com:5000/a\nb" + digest,
		"registry.example.com:5000/a" + digest + "\n",
		"registry.example.com:5000/a@sha256:" + strings.Repeat("zz", 32),
	} {
		require.Error(t, CheckPinned(bad), "%q", bad)
	}
}

// A detached signature verifies over bytes in memory, the way a station checks the session-image
// it fetched without writing it to disk first.
func TestVerifySignature(t *testing.T) {
	t.Parallel()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	data := []byte("registry.example.com:5000/pixel-cloud/session@sha256:" + strings.Repeat("ab", 32) + "\n")
	digest := sha256.Sum256(data)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, FileMessage(digest[:])))

	require.NoError(t, VerifySignature(data, sig, pub))
	require.NoError(t, VerifySignature(data, sig+"\n", pub), "trailing newline tolerated")

	other, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	require.Error(t, VerifySignature(data, sig, other), "another owner's key")
	require.Error(t, VerifySignature(append(data, '!'), sig, pub), "changed bytes")
	require.Error(t, VerifySignature(data, "not base64!!", pub), "damaged signature")
}

// The owner's station certificate binds a station's name, its identity key and its DTLS
// fingerprint; the browser opens it with the owner's key and rejects a change.
func TestStationCert(t *testing.T) {
	t.Parallel()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	cert := StationCert{
		Name:        "alice-pc",
		Identity:    base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize)),
		Fingerprint: "sha-256 " + strings.Repeat("AB:", 31) + "CD",
	}

	require.NoError(t, cert.Check())

	for name, bad := range map[string]StationCert{
		"name":        {Name: "Alice PC", Identity: cert.Identity, Fingerprint: cert.Fingerprint},
		"identity":    {Name: cert.Name, Identity: "short", Fingerprint: cert.Fingerprint},
		"fingerprint": {Name: cert.Name, Identity: cert.Identity, Fingerprint: "sha-256 ab:cd"},
	} {
		require.Error(t, bad.Check(), name)
	}

	data, err := SignDocument(priv, cert)
	require.NoError(t, err)

	var got StationCert
	require.NoError(t, OpenDocument(data, pub, &got))
	require.Equal(t, cert, got)
	require.NotContains(t, string(mustBody(t, data)), "trusted", "a certificate from before the trusted flag keeps its body")

	cert.Trusted = true
	data, err = SignDocument(priv, cert)
	require.NoError(t, err)

	got = StationCert{}
	require.NoError(t, OpenDocument(data, pub, &got))
	require.True(t, got.Trusted)

	other, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	require.Error(t, OpenDocument(data, other, &got), "another owner's key")

	// A changed body no longer matches the signature (the name lives in the base64 body).
	var doc Signed
	require.NoError(t, json.Unmarshal(data, &doc))
	doc.Body = base64.StdEncoding.EncodeToString([]byte(`{"name":"evil-pc","identity":"","fingerprint":""}`))
	tampered, err := json.Marshal(doc)
	require.NoError(t, err)
	require.Error(t, OpenDocument(tampered, pub, &got), "a changed body")
}

// mustBody is the body a signed document signs.
func mustBody(t *testing.T, data []byte) []byte {
	t.Helper()

	var doc Signed
	require.NoError(t, json.Unmarshal(data, &doc))

	body, err := base64.StdEncoding.DecodeString(doc.Body)
	require.NoError(t, err)

	return body
}
