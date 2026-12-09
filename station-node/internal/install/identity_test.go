package install

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
	"github.com/stretchr/testify/require"
)

// makeKey creates the station's identity key and DTLS certificate in the service's own directory,
// apart from the WireGuard key, and the public key is a valid Ed25519 key the owner can later
// certify.
func TestIdentityKey(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	host := &Host{Root: t.TempDir(), DryRun: true, In: bufio.NewReader(strings.NewReader("")), Out: &out}

	require.NoError(t, host.makeKey())
	require.True(t, host.exists(wgKeyPath), "wireguard key")
	require.True(t, host.exists(identityKeyPath), "identity key")
	require.True(t, host.exists(dtlsCertPath), "DTLS certificate")
	require.Equal(t, stationKeysDir, filepath.Dir(identityKeyPath))

	certText, err := os.ReadFile(host.path(dtlsCertPath))
	require.NoError(t, err)
	_, err = wrtc.LoadCertificate(string(certText))
	require.NoError(t, err)

	pubText, err := host.identityPublicKey()
	require.NoError(t, err)

	pub, err := base64.StdEncoding.DecodeString(pubText)
	require.NoError(t, err)
	require.Len(t, pub, ed25519.PublicKeySize)

	// A second run keeps the keys as they are.
	first, err := readSecretText(host.path(identityKeyPath))
	require.NoError(t, err)
	require.NoError(t, host.makeKey())
	again, err := readSecretText(host.path(identityKeyPath))
	require.NoError(t, err)
	require.Equal(t, first, again, "identity key is stable across runs")

	againCert, err := os.ReadFile(host.path(dtlsCertPath))
	require.NoError(t, err)
	require.Equal(t, certText, againCert, "DTLS certificate is stable across runs")

	// The service reads the keys through its group but does not own them.
	require.NoError(t, host.ownStationKeys())
	assertMode(t, host.path(stationKeysDir), 0o750)
	assertMode(t, host.path(identityKeyPath), 0o640)
	assertMode(t, host.path(dtlsCertPath), 0o640)
	require.Contains(t, out.String(), "chown root:pixelcloud")
}
