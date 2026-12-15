package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
)

// Route is one of the gateway's own routes.
type Route struct {
	Method  string
	Path    string
	Handler http.HandlerFunc
}

// proxied is a gRPC service whose HTTP routes grpc-gateway serves under prefix.
type proxied struct {
	prefix   string
	conn     *grpc.ClientConn
	register func(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error
}

// router serves the gateway's own routes and grpc-gateway's behind the middlewares of the edge.
type router struct {
	mux   *chi.Mux
	gwMux *runtime.ServeMux
}

// newRouter puts the middlewares in order: telemetry, CORS, the given ones, then request id,
// access log and recovery.
func newRouter(log *slog.Logger, c config.Cors, middlewares ...func(http.Handler) http.Handler) *router {
	r := &router{mux: chi.NewMux(), gwMux: newGatewayMux()}

	// Traces and HTTP metrics through the providers telemetry.Setup installs, and the trace
	// context taken from the caller.
	r.mux.Use(otelhttp.NewMiddleware("http"))
	r.mux.Use(cors.Handler(cors.Options{
		AllowedMethods:   c.AllowedMethods,
		AllowedOrigins:   c.AllowedOrigins,
		AllowedHeaders:   c.AllowedHeaders,
		ExposedHeaders:   c.ExposedHeaders,
		MaxAge:           c.MaxAge,
		Debug:            c.Debug,
		AllowCredentials: c.AllowCredentials,
	}))
	r.mux.Use(middlewares...)
	r.mux.Use(chimw.RequestID)
	// No chimw.RealIP: it trusts addresses the client writes into headers, which would let a
	// player choose the place the hub sees and the address of a login session. No chimw.Logger:
	// it logs the client's address and the query.
	r.mux.Use(accessLog(log))
	r.mux.Use(chimw.Recoverer)

	return r
}

func (r *router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mux.ServeHTTP(w, req)
}

// handle registers the gateway's own routes.
func (r *router) handle(routes []Route) error {
	for _, route := range routes {
		switch route.Method {
		case http.MethodGet:
			r.mux.Get(route.Path, route.Handler)
		case http.MethodPost:
			r.mux.Post(route.Path, route.Handler)
		default:
			return fmt.Errorf("route %s %s: the gateway serves only GET and POST", route.Method, route.Path)
		}
	}

	return nil
}

// proxy serves the HTTP routes of the services through grpc-gateway, over their connections.
func (r *router) proxy(ctx context.Context, services ...proxied) error {
	for _, s := range services {
		if err := s.register(ctx, r.gwMux, s.conn); err != nil { //coverage:ignore Register*Handler over a connection does not fail
			return fmt.Errorf("proxy %s: %w", s.conn.Target(), err)
		}

		r.mux.Handle(s.prefix+"/*", r.gwMux)
	}

	return nil
}

// newGatewayMux is grpc-gateway's mux as the services need it: errors as apperror writes them.
// Its default header matcher passes on only the headers it maps itself (cookies, user agent, its own
// X-Forwarded-For); LegacyHeaderMatcher, which passes on Grpc-Metadata-* as any metadata the client
// names, must not be used (TestGatewayMux_ClientCannotWriteTheMetadataTheServicesTrust).
func newGatewayMux() *runtime.ServeMux {
	return runtime.NewServeMux(
		runtime.WithErrorHandler(apperror.GRPCAppErrorHandler),
		runtime.WithRoutingErrorHandler(routingError),
	)
}

// routingError answers a known path with a wrong method 405, as HTTP says: grpc-gateway turns it
// into Unimplemented, which its error handler writes as 501. The body is the same error JSON.
func routingError(ctx context.Context, mux *runtime.ServeMux, m runtime.Marshaler, w http.ResponseWriter, r *http.Request, httpStatus int) {
	if httpStatus == http.StatusMethodNotAllowed {
		w = methodNotAllowedWriter{w}
	}

	runtime.DefaultRoutingErrorHandler(ctx, mux, m, w, r, httpStatus)
}

// methodNotAllowedWriter writes the 501 of a routing error as 405.
type methodNotAllowedWriter struct{ http.ResponseWriter }

func (w methodNotAllowedWriter) WriteHeader(code int) {
	if code == http.StatusNotImplemented {
		code = http.StatusMethodNotAllowed
	}

	w.ResponseWriter.WriteHeader(code)
}
