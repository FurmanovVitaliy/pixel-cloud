package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log/slog"
	"maps"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/transport/grpcapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A station must not reach the gateway's RPC: it could pose as the gateway.
func TestServers_SplitTheAPIByCaller(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{Env: "prod"}
	cfg.GRPC.Port = 44046
	cfg.GRPC.Timeout = time.Second
	cfg.GatewayGRPC.Host = "127.0.0.1"
	cfg.GatewayGRPC.Port = 44047
	log := slog.New(slog.DiscardHandler)

	station, gateway, err := servers(log, cfg,
		grpcapi.NewHubStationAPI(nil, nil, nil),
		grpcapi.NewHubAPI(nil, nil, false), grpcapi.NewHubSignalingAPI(nil, nil, ice.Config{}))
	require.NoError(t, err)

	// Every listener answers grpc.health.v1 besides its own API.
	assert.Equal(t, []string{"grpc.health.v1.Health", "hub.StationNodeHub"}, slices.Sorted(maps.Keys(station.ServiceInfo())))
	assert.Equal(t, []string{"grpc.health.v1.Health", "hub.GameLibrary", "hub.GatewayHub"}, slices.Sorted(maps.Keys(gateway.ServiceInfo())))
}

// selfSigned writes a certificate and key that serve as both the hub's and the clients' CA.
func selfSigned(t *testing.T) (certFile, keyFile string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "c.pem"), filepath.Join(dir, "k.pem")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))

	return certFile, keyFile
}

// The owner's panel has a listener of its own with HubAdmin alone; without a port there is
// none.
func TestAdminServer(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{Env: "prod"}
	cfg.GRPC.Timeout = time.Second
	log := slog.New(slog.DiscardHandler)

	none, err := adminServer(log, cfg, grpcapi.NewHubAdminAPI(nil, nil, nil, nil, nil))
	require.NoError(t, err)
	assert.Nil(t, none)

	cfg.TLS.Cert, cfg.TLS.Key = selfSigned(t)
	cfg.AdminGRPC.Host, cfg.AdminGRPC.Port, cfg.AdminGRPC.ClientCA = "127.0.0.1", 44048, cfg.TLS.Cert
	admin, err := adminServer(log, cfg, grpcapi.NewHubAdminAPI(nil, nil, nil, nil, nil))
	require.NoError(t, err)
	assert.Equal(t, []string{"admin.HubAdmin", "grpc.health.v1.Health"}, slices.Sorted(maps.Keys(admin.ServiceInfo())))

	cfg.AdminGRPC.ClientCA = filepath.Join(t.TempDir(), "missing.pem")
	_, err = adminServer(log, cfg, grpcapi.NewHubAdminAPI(nil, nil, nil, nil, nil))
	assert.Error(t, err)
}

// With tls.ca the gateway's listener is mutual TLS; a CA that does not open is an error, not a
// listener that takes anyone.
func TestServers_GatewayListenerNeedsTheServicesCA(t *testing.T) {
	t.Parallel()

	certFile, keyFile := selfSigned(t)

	cfg := &config.Config{Env: "prod"}
	cfg.GRPC.Port, cfg.GRPC.Timeout, cfg.GatewayGRPC.Port = 44046, time.Second, 44047
	cfg.TLS.Cert, cfg.TLS.Key, cfg.TLS.CA = certFile, keyFile, certFile
	log := slog.New(slog.DiscardHandler)

	_, gateway, err := servers(log, cfg, grpcapi.NewHubStationAPI(nil, nil, nil), grpcapi.NewHubAPI(nil, nil, false))
	require.NoError(t, err)
	assert.Contains(t, gateway.ServiceInfo(), "hub.GameLibrary")

	cfg.TLS.CA = filepath.Join(t.TempDir(), "missing.pem")
	_, _, err = servers(log, cfg, grpcapi.NewHubStationAPI(nil, nil, nil), grpcapi.NewHubAPI(nil, nil, false))
	assert.Error(t, err)
}
