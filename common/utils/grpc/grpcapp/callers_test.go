package grpcapp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// callFrom is the context of a call whose connection verified cert, or verified none for nil.
func callFrom(cert *x509.Certificate) context.Context {
	info := credentials.TLSInfo{}
	if cert != nil {
		info.State = tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{cert}}}
	}

	return peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}, AuthInfo: info})
}

func named(uris ...string) *x509.Certificate {
	cert := &x509.Certificate{}

	for _, u := range uris {
		parsed, err := url.Parse(u)
		if err != nil {
			panic(err)
		}

		cert.URIs = append(cert.URIs, parsed)
	}

	return cert
}

func TestAllowCallers(t *testing.T) {
	t.Parallel()

	app := (&ServerGRPC{}).AllowCallers(Callers{
		"/sso.Auth/Login":        {"gateway"},
		"/sso.Auth/VerifyAccess": {"hub", "gateway"},
	})

	gateway, hub := named("spiffe://pixelcloud/gateway"), named("spiffe://pixelcloud/hub")

	for _, tc := range []struct {
		name   string
		ctx    context.Context
		method string
		ok     bool
	}{
		{"its own method", callFrom(gateway), "/sso.Auth/Login", true},
		{"a method open to several", callFrom(hub), "/sso.Auth/VerifyAccess", true},
		{"another service's method", callFrom(hub), "/sso.Auth/Login", false},
		{"a method without a rule", callFrom(gateway), "/sso.Auth/ResetPasswordByRecovery", false},
		{"no verified certificate", callFrom(nil), "/sso.Auth/Login", false},
		{"no peer at all", context.Background(), "/sso.Auth/Login", false},
		{"a certificate naming nobody", callFrom(named()), "/sso.Auth/Login", false},
		{"another trust domain", callFrom(named("spiffe://other/gateway")), "/sso.Auth/Login", false},
		{"a certificate naming two", callFrom(named("spiffe://pixelcloud/gateway", "spiffe://pixelcloud/hub")), "/sso.Auth/Login", false},
		{"health with any verified certificate", callFrom(named()), "/grpc.health.v1.Health/Check", true},
		{"reflection with any verified certificate", callFrom(named()), "/grpc.reflection.v1.ServerReflection/ServerReflectionInfo", true},
		{"health without one", callFrom(nil), "/grpc.health.v1.Health/Check", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := app.callerAllowed(tc.ctx, tc.method)
			if tc.ok {
				assert.NoError(t, err)
				return
			}

			assert.Equal(t, codes.PermissionDenied, status.Code(err), "got %v", err)
		})
	}
}

// A server without rules lets every call through, as before.
func TestAllowCallers_NotSetChecksNothing(t *testing.T) {
	t.Parallel()

	assert.NoError(t, (&ServerGRPC{}).callerAllowed(context.Background(), "/sso.Auth/Login"))
}
