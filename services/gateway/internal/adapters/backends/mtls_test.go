package backends

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
)

type pair struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// issue signs template with parent, or by itself without one, and writes the PEM files.
func issue(t *testing.T, dir, name string, parent *pair, template *x509.Certificate) pair {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template.SerialNumber = big.NewInt(time.Now().UnixNano())
	template.NotBefore, template.NotAfter = time.Now().Add(-time.Hour), time.Now().Add(time.Hour)

	signer, signerKey := template, key
	if parent != nil {
		signer, signerKey = parent.cert, parent.key
	}

	der, err := x509.CreateCertificate(rand.Reader, template, signer, &key.PublicKey, signerKey)
	require.NoError(t, err)

	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(dir, name+".pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name+".key"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))

	return pair{cert, key}
}

func serviceCert(name string) *x509.Certificate {
	return &x509.Certificate{
		Subject:     pkix.Name{CommonName: name},
		DNSNames:    []string{"localhost"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		URIs:        []*url.URL{{Scheme: "spiffe", Host: "pixelcloud", Path: "/" + name}},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		KeyUsage:    x509.KeyUsageDigitalSignature,
	}
}

// startMutualTLS runs a health server that takes only clients with a certificate from the CA.
func startMutualTLS(t *testing.T, dir string) string {
	t.Helper()

	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "auth.pem"), filepath.Join(dir, "auth.key"))
	require.NoError(t, err)

	caPEM, err := os.ReadFile(filepath.Join(dir, "ca.pem"))
	require.NoError(t, err)

	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(caPEM)

	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, MinVersion: tls.VersionTLS13,
	})))
	healthpb.RegisterHealthServer(srv, health.NewServer())

	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	return lis.Addr().String()
}

// With its client certificate the gateway reaches a service that asks for one; without it the
// service refuses the handshake.
func TestDial_ShowsTheGatewaysCertificate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ca := issue(t, dir, "ca", nil, &x509.Certificate{Subject: pkix.Name{CommonName: "CA"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign})
	issue(t, dir, "auth", &ca, serviceCert("auth"))
	issue(t, dir, "gateway", &ca, serviceCert("gateway"))

	addr := startMutualTLS(t, dir)
	check := func(clients config.Clients) error {
		conns, err := Dial(clients, "")
		require.NoError(t, err)

		defer conns.Close()

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		_, err = healthpb.NewHealthClient(conns.Auth).Check(ctx, &healthpb.HealthCheckRequest{})

		return err
	}

	service := config.Client{Address: addr, Secure: true}

	require.NoError(t, check(config.Clients{
		Auth: service, Hub: service,
		CA: filepath.Join(dir, "ca.pem"), Cert: filepath.Join(dir, "gateway.pem"), Key: filepath.Join(dir, "gateway.key"),
	}))

	assert.Error(t, check(config.Clients{Auth: service, Hub: service, CA: filepath.Join(dir, "ca.pem")}), "no client certificate")
}

// A client certificate the gateway cannot read, or a CA file without a certificate, fails Dial.
func TestDial_BadFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	issue(t, dir, "ca", nil, &x509.Certificate{Subject: pkix.Name{CommonName: "CA"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "empty.pem"), []byte("nothing"), 0o600))

	secure := config.Client{Address: "127.0.0.1:1", Secure: true}

	_, err := Dial(config.Clients{Auth: secure, Hub: secure, CA: filepath.Join(dir, "empty.pem")}, "")
	require.ErrorContains(t, err, "no certificate")

	_, err = Dial(config.Clients{Auth: secure, Hub: secure, CA: filepath.Join(dir, "ca.pem"), Cert: filepath.Join(dir, "none.pem"), Key: filepath.Join(dir, "none.key")}, "")
	require.ErrorContains(t, err, "client certificate")
}
