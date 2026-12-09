package backends

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
)

// Conns are the connections to the services behind the gateway.
type Conns struct {
	Auth *grpc.ClientConn
	Hub  *grpc.ClientConn
}

// Dial prepares the connections to auth and the hub; gRPC connects on the first call, so Dial
// touches no network. A secure service's certificate is checked against caFile; with a client
// certificate the gateway also shows the services who it is.
func Dial(clients config.Clients, caFile string) (*Conns, error) {
	if clients.CA != "" {
		caFile = clients.CA
	}

	tlsConfig := clientTLS(caFile, clients.Cert, clients.Key)

	auth, err := dial(clients.Auth, tlsConfig)
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}

	hub, err := dial(clients.Hub, tlsConfig)
	if err != nil {
		_ = auth.Close()
		return nil, fmt.Errorf("hub: %w", err)
	}

	return &Conns{Auth: auth, Hub: hub}, nil
}

// clientTLS is the TLS of a secure service: its certificate checked against caFile, and the
// gateway's own when certFile is set. It is read lazily: without a secure service nothing is read.
func clientTLS(caFile, certFile, keyFile string) func() (*tls.Config, error) {
	return func() (*tls.Config, error) {
		caPEM, err := os.ReadFile(caFile) //nolint:gosec // G304: the CA path is the operator's config
		if err != nil {
			return nil, fmt.Errorf("TLS: the services' CA: %w", err)
		}

		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("TLS: no certificate in %s", caFile)
		}

		cfg := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}

		if certFile != "" {
			cert, err := tls.LoadX509KeyPair(certFile, keyFile)
			if err != nil {
				return nil, fmt.Errorf("TLS: the gateway's client certificate: %w", err)
			}

			cfg.Certificates = []tls.Certificate{cert}
		}

		return cfg, nil
	}
}

func dial(c config.Client, tlsConfig func() (*tls.Config, error)) (*grpc.ClientConn, error) {
	transport := insecure.NewCredentials()

	if c.Secure {
		cfg, err := tlsConfig()
		if err != nil {
			return nil, err
		}

		transport = credentials.NewTLS(cfg)
	}

	return grpc.NewClient(c.Address,
		grpc.WithTransportCredentials(transport),
		// Traces and RPC metrics, and the trace context passed on to the server.
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithUnaryInterceptor(callTimeout(c.Timeout)),
	)
}

// Close closes both connections.
func (c *Conns) Close() error {
	return errors.Join(c.Auth.Close(), c.Hub.Close())
}

// callTimeout bounds a unary call to timeout, unless the call already has an earlier
// deadline; 0 adds none. Calls are never repeated: a repeated POST /play could start a second
// container.
func callTimeout(timeout time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if timeout > 0 {
			var cancel context.CancelFunc

			ctx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}

		return invoker(ctx, method, req, reply, cc, opts...)
	}
}
