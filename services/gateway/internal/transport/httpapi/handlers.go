package httpapi

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"
	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	hub "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/middleware"
)

// handler serves the gateway's own routes: the login callbacks, the signaling WebSocket and health.
type handler struct {
	log       *slog.Logger
	auth      sso.AuthClient
	hub       hub.GatewayHubClient
	ready     map[string]healthpb.HealthClient
	upgrader  websocket.Upgrader
	keepAlive keepAlive
	// conns bounds the open signaling WebSockets; messages and burst a client's messages on one.
	conns    *middleware.ConnLimit
	messages rate.Limit
	burst    int
}

// newHandler builds the gateway's own handlers over the connections to auth and the hub.
// allowedOrigins are the CORS origins; the signaling WebSocket accepts only them.
func newHandler(log *slog.Logger, authConn, hubConn *grpc.ClientConn, allowedOrigins []string) *handler {
	return (&handler{
		log:  log,
		auth: sso.NewAuthClient(authConn),
		hub:  hub.NewGatewayHubClient(hubConn),
		ready: map[string]healthpb.HealthClient{
			"auth": healthpb.NewHealthClient(authConn),
			"hub":  healthpb.NewHealthClient(hubConn),
		},
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     originChecker(allowedOrigins),
		},
		keepAlive: defaultKeepAlive,
	}).withLimits(config.Default().Limits)
}

// withLimits sets the bounds of the signaling WebSocket from the configuration.
func (h *handler) withLimits(l config.Limits) *handler {
	h.conns = middleware.NewConnLimit(l.SignalingPerAddress, l.SignalingTotal)
	h.messages, h.burst = rate.Limit(l.SignalingMessagesPerSecond), l.SignalingMessageBurst

	return h
}

// originChecker accepts a request without an Origin header — not a browser, so not a
// cross-site request — or one whose Origin is in allowed.
func originChecker(allowed []string) func(r *http.Request) bool {
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}

		for _, a := range allowed {
			if strings.EqualFold(origin, a) {
				return true
			}
		}

		return false
	}
}

// routes are the gateway's own routes; grpc-gateway serves the rest.
func (h *handler) routes() []Route {
	return []Route{
		{
			Method:  http.MethodGet,
			Path:    "/auth/github-callback",
			Handler: h.HandleOAuthCallback,
		},
		{
			Method:  http.MethodGet,
			Path:    "/auth/steam-callback",
			Handler: h.HandleSteamCallback,
		},
		{
			Method:  http.MethodGet,
			Path:    "/play",
			Handler: h.StartWebRtcSignaling,
		},
		{
			Method:  http.MethodGet,
			Path:    "/healthz",
			Handler: h.Healthz,
		},
		{
			Method:  http.MethodGet,
			Path:    "/readyz",
			Handler: h.Readyz,
		},
	}
}
