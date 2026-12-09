// TODO:Refactor log levels for this package
package grpcapp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
)

// ApiGRPC is a service that registers itself on the gRPC server.
//
//nolint:revive,staticcheck // var-naming/ST1003: renaming ApiGRPC to APIGRPC affects importers; deferred to a cross-module pass
type ApiGRPC interface {
	Register(server *grpc.Server)
}

// ServerGRPC is a gRPC server with keepalive, a stop timeout and optional TLS.
type ServerGRPC struct {
	log        *slog.Logger
	gRPCServer *grpc.Server
	host       string
	port       int
	// privateOnly rejects callers outside loopback and private networks.
	privateOnly bool
	// callers, when set, opens each method only to the services its rule names (AllowCallers).
	callers map[string]map[string]bool
	// stopTimeout is how long Stop lets running calls finish before closing them.
	stopTimeout time.Duration
	// health answers grpc.health.v1: SERVING while the server runs, NOT_SERVING once it stops.
	health *health.Server
}

// serverKeepalive pings an idle connection and drops it when the ping goes unanswered: a
// station whose WireGuard peer was removed, or that lost its network, stops answering, and
// its streams end within Time+Timeout instead of hanging until TCP gives up. Its games leave
// the library with it.
var serverKeepalive = keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second}

// clientKeepalivePolicy lets clients ping as often as every 10 seconds, also with no call
// running, without being dropped for it.
var clientKeepalivePolicy = keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true}

// defaultStopTimeout bounds a graceful stop: the streams of stations and players never end
// on their own, and an unbounded GracefulStop kept a stopping hub alive for good.
const defaultStopTimeout = 5 * time.Second

// New creates a new gRPC server.
func New(
	log *slog.Logger,
	port int,
	tlsEnabled bool,
	timeout time.Duration,
	tlsCertFile string,
	tlsKeyFile string,
	api ...ApiGRPC,
) *ServerGRPC {
	var opts []grpc.ServerOption

	if tlsEnabled {
		creds, err := credentials.NewServerTLSFromFile(tlsCertFile, tlsKeyFile)
		if err != nil {
			log.Error("failed to create TLS credentials", slog.String("err", err.Error()))
			// TODO: Decide is it good to panic here
			panic(err)
		}

		opts = append(opts, grpc.Creds(creds))
	} else {
		log.Warn("gRPC server is running without TLS")

		opts = append(opts, grpc.Creds(insecure.NewCredentials()))
	}

	return newServer(log, port, timeout, opts, api)
}

// NewMutualTLS is a server only clients with a certificate from clientCAFile reach: a call
// from any other process, also on loopback, fails at the handshake.
func NewMutualTLS(
	log *slog.Logger,
	port int,
	timeout time.Duration,
	tlsCertFile string,
	tlsKeyFile string,
	clientCAFile string,
	api ...ApiGRPC,
) (*ServerGRPC, error) {
	cert, err := tls.LoadX509KeyPair(tlsCertFile, tlsKeyFile)
	if err != nil {
		return nil, fmt.Errorf("the server certificate: %w", err)
	}

	caPEM, err := os.ReadFile(clientCAFile) //nolint:gosec // G304: the CA file path is an internal config parameter, not user input
	if err != nil {
		return nil, fmt.Errorf("the clients' CA: %w", err)
	}

	clientCAs := x509.NewCertPool()
	if !clientCAs.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("the clients' CA: no certificate in %s", clientCAFile)
	}

	creds := credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    clientCAs,
		MinVersion:   tls.VersionTLS13,
	})

	return newServer(log, port, timeout, []grpc.ServerOption{grpc.Creds(creds)}, api), nil
}

func newServer(log *slog.Logger, port int, timeout time.Duration, opts []grpc.ServerOption, api []ApiGRPC) *ServerGRPC {
	if len(api) == 0 {
		log.Warn("no handlers provided to gRPC server")
	}

	app := &ServerGRPC{
		log:         log,
		port:        port,
		stopTimeout: defaultStopTimeout,
		health:      health.NewServer(),
	}

	opts = append(opts,
		// Traces and RPC metrics through the providers telemetry.Setup installs.
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.KeepaliveParams(serverKeepalive),
		grpc.KeepaliveEnforcementPolicy(clientKeepalivePolicy),
		grpc.ChainUnaryInterceptor(recoverUnary(log), apperror.UnaryServerInterceptor(reportTo(log)),
			app.unaryInterceptor(), timeoutInterceptor(timeout)),
		grpc.ChainStreamInterceptor(recoverStream(log), apperror.StreamServerInterceptor(reportTo(log)),
			app.streamInterceptor()),
	)

	app.gRPCServer = grpc.NewServer(opts...)
	healthpb.RegisterHealthServer(app.gRPCServer, app.health)

	for _, handler := range api {
		handler.Register(app.gRPCServer)
	}

	return app
}

// reportTo logs an error the client got only as a generic Internal: the log keeps what happened,
// with the trace id, and the client nothing of the server's insides.
func reportTo(log *slog.Logger) apperror.Reporter {
	return func(ctx context.Context, err error) {
		log.ErrorContext(ctx, "a call failed", slog.String("error", string(apperror.ToJSON(ctx, err))))
	}
}

// ListenOn sets the address the server listens on; empty means all interfaces.
func (a *ServerGRPC) ListenOn(host string) *ServerGRPC {
	a.host = host
	return a
}

// PrivateNetworkOnly makes the server reject callers outside loopback and private networks
// with PermissionDenied. Call it before Run.
func (a *ServerGRPC) PrivateNetworkOnly() *ServerGRPC {
	a.privateOnly = true
	return a
}

func (a *ServerGRPC) address() string {
	return net.JoinHostPort(a.host, strconv.Itoa(a.port))
}

// ServiceInfo lists the services registered on the server.
func (a *ServerGRPC) ServiceInfo() map[string]grpc.ServiceInfo {
	return a.gRPCServer.GetServiceInfo()
}

// WithReflection exposes the schema of the services through gRPC reflection. It is meant
// for local and dev environments only.
func (a *ServerGRPC) WithReflection() *ServerGRPC {
	reflection.Register(a.gRPCServer)
	return a
}

// Run starts the server and blocks until the context is done or the server stops.
func (a *ServerGRPC) Run(ctx context.Context) error {
	const op = "grpcApp.Run"

	log := a.log.With(slog.String("op", op))

	var lc net.ListenConfig

	l, err := lc.Listen(ctx, "tcp", a.address())
	if err != nil {
		return fmt.Errorf("%s: listen: %w", op, err)
	}

	log.InfoContext(ctx, "gRPC server is running", slog.String("addr", l.Addr().String()))

	errCh := make(chan error, 1)

	go func() {
		err := a.gRPCServer.Serve(l)
		if err != nil {
			log.DebugContext(ctx, "gRPC Serve finished with error", slog.String("err", err.Error()))
		} else {
			log.DebugContext(ctx, "gRPC Serve finished normally")
		}

		errCh <- err
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("%s: serve: %w", op, err)
		}

		log.InfoContext(ctx, "gRPC server stopped normally")

		return nil

	case <-ctx.Done():
		log.InfoContext(ctx, "shutdown signal received")
		a.stop()

		err := <-errCh
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.WarnContext(ctx, "server stopped with error during shutdown", slog.String("err", err.Error()))
		}

		log.InfoContext(ctx, "gRPC server stopped gracefully")

		return nil
	}
}

// Stop stops the server gracefully, letting running calls finish for up to stopTimeout.
func (a *ServerGRPC) Stop() {
	const op = "grpcApp.Stop"
	if a.gRPCServer != nil {
		a.log.With(slog.String("op", op)).Info("stopping gRPC server")
		// Callers that check health stop sending calls before the server stops taking them.
		a.health.Shutdown()
		a.stop()
	}
}

// stop lets running calls finish for up to stopTimeout and then closes what is left.
func (a *ServerGRPC) stop() {
	done := make(chan struct{})

	go func() {
		a.gRPCServer.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(a.stopTimeout):
		a.log.Warn("calls still running after the stop timeout, closing them", slog.Duration("timeout", a.stopTimeout))
		a.gRPCServer.Stop()
		<-done
	}
}

func timeoutInterceptor(timeout time.Duration) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		if _, hasDeadline := ctx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc

			ctx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}

		return handler(ctx, req)
	}
}
