package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"google.golang.org/grpc"

	"github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/middleware"
)

// New is the gateway's HTTP API: its own routes and the services' through grpc-gateway, behind
// the middlewares of the edge.
func New(ctx context.Context, log *slog.Logger, cfg *config.Config, authConn, hubConn *grpc.ClientConn) (http.Handler, error) {
	// Client forwarding headers go first, so only the dev address below can replace the peer's.
	forwarding := middleware.DropClientForwarding
	if cfg.BehindProxy {
		forwarding = middleware.FromProxy
	}

	// A body is bounded before anything reads it, and cross-site requests are refused next: the
	// login cookies go with any site's form. The limit goes after forwarding: it counts the
	// client's address, not the proxy's.
	middlewares := []func(http.Handler) http.Handler{
		middleware.LimitBody(middleware.MaxBodyBytes), middleware.SameOrigin(cfg.Cors.AllowedOrigins),
		forwarding, middleware.RateLimit(cfg.Limits.GuessesPerMinute), middleware.WriteLimit(cfg.Limits.WritesPerMinute),
		middleware.SetAuthCookies,
	}
	if cfg.DevClientIP != "" {
		// A local run places its player by a public address of the operator's choice.
		middlewares = append(middlewares, middleware.FixedClientIP(cfg.DevClientIP))
	}

	r := newRouter(log, cfg.Cors, middlewares...)

	h := newHandler(log, authConn, hubConn, cfg.Cors.AllowedOrigins).withLimits(cfg.Limits)

	if err := r.handle(h.routes()); err != nil { //coverage:ignore the gateway's routes are all GET
		return nil, err
	}

	authRoute, hubRoute := cfg.Clients.Auth.Route, cfg.Clients.Hub.Route

	err := r.proxy(ctx,
		proxied{authRoute, authConn, sso.RegisterAuthHandler},
		proxied{hubRoute, hubConn, hub.RegisterGameLibraryHandler},
		// the account page and the station waiting for the owner
		proxied{hubRoute, hubConn, hub.RegisterStationEnrollmentHandler},
		proxied{hubRoute, hubConn, hub.RegisterGatewayHubHandler},
	)
	if err != nil { //coverage:ignore grpc-gateway's Register*Handler over a connection does not fail
		return nil, err
	}

	return r, nil
}
