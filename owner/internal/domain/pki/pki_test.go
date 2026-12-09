package pki

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCAAndCerts(t *testing.T) {
	t.Parallel()

	caKey, caCert, err := NewCA()
	require.NoError(t, err)

	files, err := ServiceCerts(caKey, caCert, netip.MustParseAddr("10.0.0.1"))
	require.NoError(t, err)
	assert.Contains(t, files, "hub.pem")
	assert.Contains(t, files, "auth.key")

	panelKey, panelCert, err := NewPanelCert(caKey, caCert, time.Hour)
	require.NoError(t, err)
	assert.NotEmpty(t, panelKey)
	assert.False(t, Expiring(panelCert, 30*time.Minute))
	assert.True(t, Expiring(panelCert, 2*time.Hour))
	assert.True(t, Expiring([]byte("bad"), time.Hour))

	_, _, err = NewServiceCert([]byte("bad"), caCert, "hub", nil)
	require.Error(t, err)
	_, _, err = NewPanelCert([]byte("bad"), caCert, time.Hour)
	require.Error(t, err)
	_, err = ServiceCerts([]byte("bad"), caCert, netip.MustParseAddr("10.0.0.1"))
	require.Error(t, err)

	badKey := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: []byte("bad")})
	_, _, err = NewServiceCert(badKey, caCert, "hub", nil)
	require.Error(t, err)

	badCert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("bad")})
	_, _, err = NewServiceCert(caKey, badCert, "hub", []net.IP{net.IPv4(127, 0, 0, 1)})
	require.Error(t, err)

	// Valid key + invalid CA cert bytes
	k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	kDER, err := x509.MarshalECPrivateKey(k)
	require.NoError(t, err)
	_, _, err = NewServiceCert(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kDER}), badCert, "hub", nil)
	require.Error(t, err)
}

func TestStationCertAndSign(t *testing.T) {
	t.Parallel()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	fp := "sha-256 " + strings.Repeat("AB:", 31) + "CD"
	id := strings.Repeat("A", 43) + "="

	cert, err := CertifyStation(priv, "alice-pc", id, fp, true)
	require.NoError(t, err)

	trusted, err := StationTrusted(pub, cert, "alice-pc", id, fp)
	require.NoError(t, err)
	assert.True(t, trusted)

	_, err = StationTrusted(pub, cert, "bob-pc", id, fp)
	require.Error(t, err)

	_, err = StationTrusted(pub, []byte("bad"), "alice-pc", id, fp)
	require.Error(t, err)

	_, err = CertifyStation(priv, "alice-pc", id, "", false)
	require.Error(t, err)

	assert.NotEmpty(t, SignDigest(priv, make([]byte, 32)))
}
