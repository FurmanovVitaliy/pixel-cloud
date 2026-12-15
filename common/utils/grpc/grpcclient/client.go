package grpcclient

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"sync"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// GRPCClientManager lazily creates and caches gRPC client connections by name.
type GRPCClientManager struct { //nolint:revive // stutter: the name is a code anchor in docs/; renaming it is churn without a behavior change
	mu          sync.Mutex
	clients     map[string]*grpc.ClientConn
	tlsCertFile string
	tlsKeyFile  string
	// identity, when set, is the client certificate every secure connection presents, with the
	// CA its servers are checked against (WithIdentity).
	identity credentials.TransportCredentials
	log      *slog.Logger
}

// WithIdentity makes every secure connection present the service's certificate and check the
// server against caFile instead of trusting tlsCertFile itself: what a server built with
// grpcapp.NewMutualTLS and AllowCallers asks of its callers.
func (cm *GRPCClientManager) WithIdentity(certFile, keyFile, caFile string) (*GRPCClientManager, error) {
	creds, err := MutualTLS(certFile, keyFile, caFile)
	if err != nil {
		return nil, err
	}

	cm.identity = creds

	return cm, nil
}

// MutualTLS is the transport of a service calling another: it presents certFile, named by its URI
// SAN spiffe://pixelcloud/<service>, and takes only a server whose certificate caFile issued for
// the address it dials.
func MutualTLS(certFile, keyFile, caFile string) (credentials.TransportCredentials, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("the client certificate: %w", err)
	}

	caPEM, err := os.ReadFile(caFile) //nolint:gosec // G304: the CA file path is an internal config parameter, not user input
	if err != nil {
		return nil, fmt.Errorf("the services' CA: %w", err)
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("the services' CA: no certificate in %s", caFile)
	}

	return credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      roots,
		MinVersion:   tls.VersionTLS13,
	}), nil
}

// NewGRPCClientManager creates a manager with the given TLS files.
func NewGRPCClientManager(logger *slog.Logger, tlsCertFile, tlsKeyFile string) *GRPCClientManager {
	return &GRPCClientManager{
		clients:     make(map[string]*grpc.ClientConn),
		tlsCertFile: tlsCertFile,
		tlsKeyFile:  tlsKeyFile,
		log:         logger,
	}
}

// GetClient returns the connection for the name, dialing it on first use.
func (cm *GRPCClientManager) GetClient(name, target string, secure bool) (*grpc.ClientConn, error) {
	const op = "grpcClient.GetClient"

	log := cm.log.With(slog.String("op", op), slog.String("name", name), slog.String("target", target), slog.Bool("secure", secure))
	log.Debug("init lazy client connection")
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if conn, exists := cm.clients[name]; exists {
		return conn, nil
	}

	// Traces and RPC metrics, and the trace context passed on to the server.
	opts := []grpc.DialOption{grpc.WithStatsHandler(otelgrpc.NewClientHandler())}

	switch {
	case secure && cm.identity != nil:
		opts = append(opts, grpc.WithTransportCredentials(cm.identity))
	case secure:
		creds, err := credentials.NewClientTLSFromFile(cm.tlsCertFile, "")
		if err != nil {
			log.Error("failed to create TLS credentials", slog.String("err", err.Error()))
			return nil, fmt.Errorf("failed to create TLS credentials: %w", err)
		}

		opts = append(opts, grpc.WithTransportCredentials(creds))
	default:
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		log.Error("failed to create client", slog.String("target", target), slog.String("err", err.Error()))
		return nil, fmt.Errorf("failed to create client for %s: %w", target, err)
	}

	cm.clients[name] = conn

	return conn, nil
}

// GetClients returns a copy of the clients by name: request handlers read it without a lock
// while Close empties the manager's own map.
func (cm *GRPCClientManager) GetClients() map[string]*grpc.ClientConn {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	return maps.Clone(cm.clients)
}

// CloseClient closes the connection registered under the target and forgets it.
func (cm *GRPCClientManager) CloseClient(target string) {
	const op = "grpcClient.CloseClient"
	cm.log.With(slog.String("op", op)).Info("closing client", slog.String("target", target))
	cm.mu.Lock()
	defer cm.mu.Unlock()

	conn, exists := cm.clients[target]
	if exists {
		_ = conn.Close()

		delete(cm.clients, target)
	}
}

// Close closes every cached connection.
func (cm *GRPCClientManager) Close() {
	const op = "grpcClient.Close"

	cm.log.With(slog.String("op", op)).Info("closing GRPC clients")
	defer cm.log.With(slog.String("op", op)).Info("all clients closed")

	cm.mu.Lock()
	defer cm.mu.Unlock()

	for target, conn := range cm.clients {
		cm.log.Info("closing client", slog.String("target", target))

		if conn != nil {
			_ = conn.Close()
		}

		delete(cm.clients, target)
	}
}
