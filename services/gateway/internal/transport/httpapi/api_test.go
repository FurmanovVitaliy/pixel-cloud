package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	hub "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/gateway"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/middleware"
)

const site = "https://site.example"

// apiAuth answers the start of an OAuth login, as auth does.
type apiAuth struct {
	sso.UnimplementedAuthServer
}

func (apiAuth) OAuth(context.Context, *sso.OAuthRequest) (*sso.OAuthResponse, error) {
	return &sso.OAuthResponse{AuthUrl: "https://github.com/login/oauth/authorize?state=s123", Provider: "github"}, nil
}

// serve runs a gRPC server with the given services and a SERVING health, and returns a client.
func serve(t *testing.T, register func(*grpc.Server)) *grpc.ClientConn {
	t.Helper()

	srv := grpc.NewServer()
	register(srv)
	healthpb.RegisterHealthServer(srv, health.NewServer())

	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func testAPI(t *testing.T) http.Handler {
	t.Helper()

	return testAPIWith(t, serve(t, func(s *grpc.Server) { hub.RegisterGatewayHubServer(s, hub.UnimplementedGatewayHubServer{}) }))
}

func testAPIWith(t *testing.T, hubConn *grpc.ClientConn, change ...func(*config.Config)) http.Handler {
	t.Helper()

	authConn := serve(t, func(s *grpc.Server) { sso.RegisterAuthServer(s, apiAuth{}) })

	cfg := config.Default()
	cfg.Env = "local"
	cfg.Cors = config.Cors{AllowedOrigins: []string{site}, AllowedMethods: []string{"GET", "POST"}, AllowedHeaders: []string{"Content-Type"}}
	cfg.Clients = config.Clients{Auth: config.Client{Route: "/auth"}, Hub: config.Client{Route: ""}}

	for _, c := range change {
		c(&cfg)
	}

	api, err := New(t.Context(), discardLog, &cfg, authConn, hubConn)
	require.NoError(t, err)

	return api
}

// The whole edge, in its order: every request passes the middlewares before a route, the
// gateway's own routes win over grpc-gateway's, and grpc-gateway's errors are the error JSON.
func TestAPI_TheEdge(t *testing.T) {
	t.Parallel()

	api := testAPI(t)

	cases := []struct {
		name, method, path, origin, contentType, body string
		code                                          int
	}{
		{"alive", http.MethodGet, "/healthz", "", "", "", http.StatusOK},
		{"ready", http.MethodGet, "/readyz", "", "", "", http.StatusOK},
		{"a proxied route", http.MethodPost, "/auth/oauth", site, "application/json", `{"provider":"GITHUB","appId":1}`, http.StatusOK},
		{"a wrong method", http.MethodDelete, "/auth/oauth", "", "", "", http.StatusMethodNotAllowed},
		{"an unknown route", http.MethodGet, "/nowhere", "", "", "", http.StatusNotFound},
		{"a cross-site write", http.MethodPost, "/auth/oauth", "https://evil.example", "application/json", `{}`, http.StatusForbidden},
		{"a form", http.MethodPost, "/auth/oauth", "", "application/x-www-form-urlencoded", "a=b", http.StatusUnsupportedMediaType},
		{"a body too big", http.MethodPost, "/auth/oauth", "", "application/json", `"` + strings.Repeat("a", middleware.MaxBodyBytes) + `"`, http.StatusRequestEntityTooLarge},
		{"the gateway's own callback, not grpc-gateway's", http.MethodGet, "/auth/github-callback?code=c&state=s", "", "", "", http.StatusForbidden},
	}

	for _, c := range cases {
		req := httptest.NewRequestWithContext(t.Context(), c.method, c.path, strings.NewReader(c.body))
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}

		if c.contentType != "" {
			req.Header.Set("Content-Type", c.contentType)
		}

		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)

		assert.Equal(t, c.code, rec.Code, "%s: %s", c.name, rec.Body.String())

		if c.name == "a proxied route" {
			var bound bool

			for _, ck := range rec.Result().Cookies() {
				bound = bound || (ck.Name == middleware.OAuthStateCookie && ck.Value == "s123")
			}

			assert.True(t, bound, "the start of the login binds its state to the browser")
		}
	}
}

// The gateway serves only GET and POST routes of its own: anything else fails the start.
func TestRouter_RefusesAnotherMethod(t *testing.T) {
	t.Parallel()

	r := newRouter(discardLog, config.Cors{})
	require.Error(t, r.handle([]Route{{Method: http.MethodPut, Path: "/x", Handler: func(http.ResponseWriter, *http.Request) {}}}))
	require.NoError(t, r.handle([]Route{{Method: http.MethodPost, Path: "/x", Handler: func(http.ResponseWriter, *http.Request) {}}}))
}

// libraryProbe answers GET /games and reports the client address grpc-gateway passed on.
type libraryProbe struct {
	hub.UnimplementedGameLibraryServer

	got chan string
}

func (p libraryProbe) GamesLibrary(ctx context.Context, _ *hub.GamesLibraryRequest) (*hub.GamesLibraryResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	p.got <- gateway.ParseGatewayMetadata(md).ForwardedFor

	return &hub.GamesLibraryResponse{}, nil
}

// Behind the proxy the client is the address the proxy names; a local run names its own; else the
// peer, whatever the client wrote.
func TestAPI_ClientAddress(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		change func(*config.Config)
		want   string
	}{
		"behind the proxy": {func(c *config.Config) { c.BehindProxy = true }, "203.0.113.7"},
		"a local run":      {func(c *config.Config) { c.DevClientIP = "192.0.2.10" }, "192.0.2.10"},
		"at the edge":      {func(*config.Config) {}, "127.0.0.1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			probe := libraryProbe{got: make(chan string, 1)}
			hubConn := serve(t, func(s *grpc.Server) { hub.RegisterGameLibraryServer(s, probe) })

			api := testAPIWith(t, hubConn, c.change)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/games", http.NoBody)
			req.RemoteAddr = "127.0.0.1:40000"
			req.Header.Set("X-Forwarded-For", "203.0.113.7")

			rec := httptest.NewRecorder()
			api.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, c.want, <-probe.got)
		})
	}
}
