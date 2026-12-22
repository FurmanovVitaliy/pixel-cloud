package trust

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPrintWebCryptoVectors prints what the browser's mirror of this file checks itself against
// (frontend/src/entities/keys/lib/crypto.test.ts): a data key wrapped here and an identity key's signature of
// a device made here. It runs only with PRINT_WEBCRYPTO_VECTORS=1. The device key and the data key
// are fixed, obviously fake bytes so the printed vectors are reproducible and do not look like
// secrets; the identity key and the wrap's ephemeral key stay random.
func TestPrintWebCryptoVectors(t *testing.T) {
	t.Parallel()

	if os.Getenv("PRINT_WEBCRYPTO_VECTORS") == "" {
		t.Skip("PRINT_WEBCRYPTO_VECTORS is not set")
	}

	b64 := base64.StdEncoding.EncodeToString

	device, err := ecdh.P256().NewPrivateKey(bytes.Repeat([]byte{0x11}, 32))
	require.NoError(t, err)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(device)
	require.NoError(t, err)

	dataKey := bytes.Repeat([]byte{0x22}, 32)
	wrapped, err := WrapDataKey(device.PublicKey(), dataKey, "user_1")
	require.NoError(t, err)

	identity, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	identityPublic, err := identity.PublicKey.ECDH()
	require.NoError(t, err)

	message := DeviceMessage("user_1", "browser", "Phone", "session-1", device.PublicKey().Bytes(), "")
	digest := sha256.Sum256(message)
	r, s, err := ecdsa.Sign(rand.Reader, identity, digest[:])
	require.NoError(t, err)

	out, err := json.MarshalIndent(map[string]string{
		"devicePrivate":   b64(pkcs8),
		"devicePublic":    b64(device.PublicKey().Bytes()),
		"dataKey":         b64(dataKey),
		"wrapped":         b64(wrapped),
		"identityPublic":  b64(identityPublic.Bytes()),
		"deviceMessage":   b64(message),
		"signature":       b64(append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)),
		"revokeMessage":   b64(RevokeMessage("user_1", "dev-1", identityPublic.Bytes())),
		"recoveryMessage": b64(RecoveryMessage("user_1", []byte{1, 2, 3}, "abc")),
	}, "", "  ")
	require.NoError(t, err)

	fmt.Println(string(out))
}
