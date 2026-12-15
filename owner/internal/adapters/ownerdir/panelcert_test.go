package ownerdir

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parseCert(t *testing.T, data []byte) *x509.Certificate {
	t.Helper()

	block, _ := pem.Decode(data)
	require.NotNil(t, block)
	cert, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)

	return cert
}

// assertP384 checks the certificate's key is ECDSA P-384, the curve Mozilla prefers where the key
// exchange is not post-quantum, and signed by the owner's CA, P-384 too, with SHA-384.
func assertP384(t *testing.T, cert *x509.Certificate) {
	t.Helper()

	key, ok := cert.PublicKey.(*ecdsa.PublicKey)
	require.True(t, ok, "%s: not an ECDSA key", cert.Subject)
	assert.Equal(t, elliptic.P384(), key.Curve, cert.Subject.String())
	assert.Equal(t, x509.ECDSAWithSHA384, cert.SignatureAlgorithm, cert.Subject.String())
}

// The panel's certificate is the owner CA's, for clients only: the hub's admin listener takes
// it, and it cannot pose as the hub.
func TestPanelCert(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	certPEM, keyPEM, caPEM, err := d.PanelCert()
	require.NoError(t, err)
	assert.Contains(t, string(keyPEM), "PRIVATE KEY")

	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(caPEM))
	cert := parseCert(t, certPEM)
	assertP384(t, cert)
	assertP384(t, parseCert(t, caPEM))

	_, err = cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
	require.NoError(t, err)
	_, err = cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
	require.Error(t, err, "not a server's")

	for _, f := range []string{"panel.pem", "panel.key"} {
		info, statErr := os.Stat(d.file(f))
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	again, _, _, err := d.PanelCert()
	require.NoError(t, err)
	assert.Equal(t, certPEM, again, "kept, not made again")
}

// A certificate about to expire is replaced. Not parallel: it changes the package's
// panelValidity, which the other tests' certificates read.
func TestPanelCert_RenewsBeforeItExpires(t *testing.T) { //nolint:paralleltest // changes panelValidity
	d := newDir(t)
	old := panelValidity
	panelValidity = 10 * 24 * time.Hour
	first, _, _, err := d.PanelCert()
	panelValidity = old

	require.NoError(t, err)

	renewed, _, _, err := d.PanelCert()
	require.NoError(t, err)
	assert.NotEqual(t, first, renewed)
	assert.True(t, parseCert(t, renewed).NotAfter.After(time.Now().Add(300*24*time.Hour)))
}
