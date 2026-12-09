//go:build e2e

package e2e

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// TestServiceCallers calls the services' own listeners as another process on the machine would:
// without a certificate it gets no connection, and with one it reaches only the methods the rule
// of the listener gives its name. An empty message is enough: the rule is checked before the
// handler reads it.
//
//nolint:paralleltest // one stack
func TestServiceCallers(t *testing.T) {
	env := smokeEnv(t)

	auth := net.JoinHostPort("127.0.0.1", os.Getenv("SMOKE_AUTH_PORT"))
	hubGateway := net.JoinHostPort("127.0.0.1", os.Getenv("SMOKE_HUB_GATEWAY_PORT"))

	caPEM, err := os.ReadFile(filepath.Join(env.dir, "ca", "rootCA.pem"))
	if err != nil {
		t.Fatal(err)
	}

	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(caPEM)

	call := func(t *testing.T, as, target, method string) error {
		t.Helper()

		cfg := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}

		if as != "" {
			cert, loadErr := tls.LoadX509KeyPair(filepath.Join(env.dir, "tls", as+".pem"), filepath.Join(env.dir, "tls", as+".key"))
			if loadErr != nil {
				t.Fatal(loadErr)
			}

			cfg.Certificates = []tls.Certificate{cert}
		}

		conn, dialErr := grpc.NewClient(target, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
		if dialErr != nil {
			t.Fatal(dialErr)
		}
		defer conn.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		return conn.Invoke(ctx, method, &emptypb.Empty{}, &emptypb.Empty{})
	}

	for _, tc := range []struct {
		name, as, target, method string
		refused                  bool
	}{
		{"no certificate, auth", "", auth, "/auth.Auth/Login", true},
		{"the gateway asks who a token is", "gateway", auth, "/auth.Auth/VerifyAccess", true},
		{"the gateway resets a password", "gateway", auth, "/auth.Auth/ResetPasswordByRecovery", true},
		{"the hub logs a player in", "hub", auth, "/auth.Auth/Login", true},
		{"the hub calls the gateway's listener", "hub", hubGateway, "/hub.GatewayHub/BindPlayer", true},
		{"no certificate, the gateway's listener", "", hubGateway, "/hub.GatewayHub/BindPlayer", true},
		{"the hub asks who a token is", "hub", auth, "/auth.Auth/VerifyAccess", false},
		{"the gateway logs a player in", "gateway", auth, "/auth.Auth/Login", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := call(t, tc.as, tc.target, tc.method)
			code := status.Code(err)

			if tc.refused {
				if code != codes.PermissionDenied && code != codes.Unavailable {
					t.Errorf("got %v, want refused (PermissionDenied, or no connection without a certificate)", err)
				}

				return
			}
			// Let through, the handler refuses the empty request on its own.
			if code == codes.PermissionDenied || code == codes.Unavailable {
				t.Errorf("got %v, want the call let through", err)
			}
		})
	}
}
