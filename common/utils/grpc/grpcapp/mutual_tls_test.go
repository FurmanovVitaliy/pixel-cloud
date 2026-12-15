package grpcapp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

type issued struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func issue(t *testing.T, parent *issued, template *x509.Certificate) issued {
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

	return issued{cert, key}
}

func newCA(t *testing.T) issued {
	t.Helper()

	return issue(t, nil, &x509.Certificate{Subject: pkix.Name{CommonName: "CA"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign})
}

func writePEM(t *testing.T, dir, name string, c issued) (certFile, keyFile string) {
	t.Helper()

	certFile, keyFile = filepath.Join(dir, name+".pem"), filepath.Join(dir, name+".key")

	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.cert.Raw}), 0o600))

	der, err := x509.MarshalECPrivateKey(c.key)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600))

	return certFile, keyFile
}

// Only a client with a certificate from the given CA gets a call through: the admin listener
// takes the owner's panel only, not any process on the VPS's loopback.
func TestNewMutualTLS(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ca, other := newCA(t), newCA(t)
	server := issue(t, &ca, &x509.Certificate{
		Subject: pkix.Name{CommonName: "hub"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature,
	})
	panel := issue(t, &ca, &x509.Certificate{Subject: pkix.Name{CommonName: "panel"}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, KeyUsage: x509.KeyUsageDigitalSignature})
	stranger := issue(t, &other, &x509.Certificate{Subject: pkix.Name{CommonName: "panel"}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, KeyUsage: x509.KeyUsageDigitalSignature})
	// The hub's own server certificate is from the same CA but not for clients.
	serverCert, serverKey := writePEM(t, dir, "server", server)
	caFile, _ := writePEM(t, dir, "ca", ca)

	app, err := NewMutualTLS(slog.New(slog.DiscardHandler), 0, time.Second, serverCert, serverKey, caFile)
	require.NoError(t, err)
	// Rules for no method: health stays open to a verified certificate, so the handshake has to
	// hand the interceptor the verified chain.
	app.AllowCallers(Callers{})

	var lc net.ListenConfig

	l, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go app.gRPCServer.Serve(l)

	t.Cleanup(app.gRPCServer.Stop)

	roots := x509.NewCertPool()

	roots.AddCert(ca.cert)

	call := func(client *issued) error {
		cfg := &tls.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS13}
		if client != nil {
			cfg.Certificates = []tls.Certificate{{Certificate: [][]byte{client.cert.Raw}, PrivateKey: client.key}}
		}

		conn, newErr := grpc.NewClient(l.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
		require.NoError(t, newErr)

		defer conn.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		_, checkErr := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})

		return checkErr
	}
	require.NoError(t, call(&panel))
	require.Error(t, call(nil), "no client certificate")
	require.Error(t, call(&stranger), "a certificate from another CA")
	require.Error(t, call(&server), "the hub's server certificate is not a client's")

	_, newErr := NewMutualTLS(slog.New(slog.DiscardHandler), 0, time.Second, serverCert, serverKey, filepath.Join(dir, "missing.pem"))
	require.Error(t, newErr)
}
