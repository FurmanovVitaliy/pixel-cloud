package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/adapters/backends"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi"
)

// App is the gateway assembled from its configuration.
type App struct {
	server *httpapi.Server
	conns  *backends.Conns
}

// New assembles the gateway; it starts nothing and dials no service yet.
func New(ctx context.Context, log *slog.Logger, cfg *config.Config) (*App, error) {
	conns, err := backends.Dial(cfg.Clients, cfg.TLS.CertPath)
	if err != nil {
		return nil, fmt.Errorf("services: %w", err)
	}

	api, err := httpapi.New(ctx, log, cfg, conns.Auth, conns.Hub)
	if err != nil { //coverage:ignore httpapi.New fails only on routes the gateway does not have
		_ = conns.Close()
		return nil, fmt.Errorf("HTTP API: %w", err)
	}

	return &App{server: httpapi.NewServer(log, cfg.HTTP, cfg.TLS, api), conns: conns}, nil
}

// Run serves until ctx is done, then stops the server within its shutdown timeout and closes the
// connections to the services.
func (a *App) Run(ctx context.Context) error {
	err := a.server.Run(ctx)

	return errors.Join(err, a.conns.Close())
}
