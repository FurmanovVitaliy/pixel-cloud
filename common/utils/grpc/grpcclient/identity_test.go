package grpcclient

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
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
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

func write(t *testing.T, dir, name string, c issued) (certFile, keyFile string) {
	t.Helper()

	certFile, keyFile = filepath.Join(dir, name+".pem"), filepath.Join(dir, name+".key")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.cert.Raw}), 0o600))

	der, err := x509.MarshalECPrivateKey(c.key)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600))

	return certFile, keyFile
}

// serve runs a health server that takes only clients with a certificate from ca.
func serve(t *testing.T, ca, server issued) string {
	t.Helper()

	clientCAs := x509.NewCertPool()
	clientCAs.AddCert(ca.cert)

	creds := credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{server.cert.Raw}, PrivateKey: server.key}},
		ClientAuth:   tls.RequireAndVerifyClientCert, ClientCAs: clientCAs, MinVersion: tls.VersionTLS13,
	})

	srv := grpc.NewServer(grpc.Creds(creds))
	healthpb.RegisterHealthServer(srv, health.NewServer())

	var lc net.ListenConfig

	l, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go srv.Serve(l)

	t.Cleanup(srv.Stop)

	return l.Addr().String()
}

func check(t *testing.T, cm *GRPCClientManager, name, target string) error {
	t.Helper()

	conn, err := cm.GetClient(name, target, true)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	_, err = healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})

	return err
}

// With an identity the manager presents the service's certificate and checks the server by the
// services' CA: a server that requires a client certificate takes the call, one from another CA
// is refused.
func TestWithIdentity(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ca, other := issue(t, nil, &x509.Certificate{Subject: pkix.Name{CommonName: "CA"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}),
		issue(t, nil, &x509.Certificate{Subject: pkix.Name{CommonName: "other"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign})
	serverTemplate := func() *x509.Certificate {
		return &x509.Certificate{
			IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, KeyUsage: x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
	}
	hubURI, err := url.Parse("spiffe://pixelcloud/hub")
	require.NoError(t, err)

	hub := issue(t, &ca, &x509.Certificate{URIs: []*url.URL{hubURI}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
	certFile, keyFile := write(t, dir, "hub", hub)
	caFile, _ := write(t, dir, "ca", ca)

	cm, err := NewGRPCClientManager(slog.New(slog.DiscardHandler), "", "").WithIdentity(certFile, keyFile, caFile)
	require.NoError(t, err)
	t.Cleanup(cm.Close)

	require.NoError(t, check(t, cm, "auth", serve(t, ca, issue(t, &ca, serverTemplate()))))
	require.Error(t, check(t, cm, "impostor", serve(t, ca, issue(t, &other, serverTemplate()))), "a server from another CA")

	plain := NewGRPCClientManager(slog.New(slog.DiscardHandler), caFile, "")
	t.Cleanup(plain.Close)
	require.Error(t, check(t, plain, "auth", serve(t, ca, issue(t, &ca, serverTemplate()))), "no client certificate")

	_, err = NewGRPCClientManager(slog.New(slog.DiscardHandler), "", "").WithIdentity(certFile, keyFile, filepath.Join(dir, "missing.pem"))
	require.Error(t, err)
}
