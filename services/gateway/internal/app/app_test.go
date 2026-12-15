package app

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
)

func testConfig() *config.Config {
	cfg := config.Default()
	cfg.HTTP.Host, cfg.HTTP.Port = "127.0.0.1", "0"
	cfg.Cors = config.Cors{AllowedOrigins: []string{"https://site.example"}}
	cfg.Clients = config.Clients{Auth: config.Client{Address: "127.0.0.1:1", Route: "/auth"}, Hub: config.Client{Address: "127.0.0.1:2"}}

	return &cfg
}

// The gateway starts without reaching its services, and stops cleanly when its context ends.
func TestApp_RunsUntilItsContextEnds(t *testing.T) {
	t.Parallel()

	a, err := New(t.Context(), slog.New(slog.DiscardHandler), testConfig())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- a.Run(ctx) }()

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}

// A secure service without a readable certificate fails the assembly, not the first request.
func TestNew_FailsOnABadCertificate(t *testing.T) {
	t.Parallel()

	cfg := testConfig()
	cfg.Clients.Hub.Secure = true
	cfg.TLS.CertPath = "/nonexistent/cert.pem"

	_, err := New(t.Context(), slog.New(slog.DiscardHandler), cfg)
	require.ErrorContains(t, err, "hub")
}
