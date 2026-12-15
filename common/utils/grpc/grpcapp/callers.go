package grpcapp

import (
	"context"
	"crypto/x509"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// Callers says which services may call each method: the key is the full method name
// ("/sso.Auth/Login"), the value the callers' names ("gateway", "hub").
type Callers map[string][]string

// identityPrefix starts the URI SAN that names a service in its certificate:
// spiffe://pixelcloud/<service>. The DNS and IP names of the same certificate are for checking
// it as a server; they name no caller.
const identityPrefix = "spiffe://pixelcloud/"

// openServices are the services grpcapp itself serves, the same on every server: any caller with
// a verified certificate reaches them. Reflection is there only on a server built WithReflection.
var openServices = []string{"/grpc.health.v1.Health/", "/grpc.reflection.v1.ServerReflection/", "/grpc.reflection.v1alpha.ServerReflection/"}

var errCallerRefused = status.Error(codes.PermissionDenied, "the method is not open to this caller")

// AllowCallers makes every call name its caller with a verified client certificate and lets it
// through only to a method the rules open to that caller: a method without a rule is refused to
// everyone. Health and reflection (openServices) need a verified certificate and no rule. It needs
// a server that verifies its clients (NewMutualTLS); on any other a call has no verified
// certificate and is refused. Call it before Run.
func (a *ServerGRPC) AllowCallers(rules Callers) *ServerGRPC {
	a.callers = make(map[string]map[string]bool, len(rules))

	for method, names := range rules {
		set := make(map[string]bool, len(names))
		for _, name := range names {
			set[name] = true
		}

		a.callers[method] = set
	}

	return a
}

// callerAllowed checks the caller of ctx against the rule of method, when the server has rules.
func (a *ServerGRPC) callerAllowed(ctx context.Context, method string) error {
	if a.callers == nil {
		return nil
	}

	cert, ok := verifiedClient(ctx)
	if !ok {
		return errCallerRefused
	}

	for _, open := range openServices {
		if strings.HasPrefix(method, open) {
			return nil
		}
	}

	name, ok := identity(cert)
	if !ok || !a.callers[method][name] {
		return errCallerRefused
	}

	return nil
}

// verifiedClient is the client certificate of ctx's connection, when the handshake verified it.
func verifiedClient(ctx context.Context) (*x509.Certificate, bool) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, false
	}

	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 || len(info.State.VerifiedChains[0]) == 0 {
		return nil, false
	}

	return info.State.VerifiedChains[0][0], true
}

// identity is the one service a certificate names; a certificate naming none or several names no
// caller.
func identity(cert *x509.Certificate) (string, bool) {
	var name string

	for _, uri := range cert.URIs {
		service, found := strings.CutPrefix(uri.String(), identityPrefix)
		if !found || service == "" {
			continue
		}

		if name != "" {
			return "", false
		}

		name = service
	}

	return name, name != ""
}
