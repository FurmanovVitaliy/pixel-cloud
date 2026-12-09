package grpcapi

import (
	"context"
	"testing"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Every method of auth has exactly one rule, and every rule is of a method auth serves: a new
// method is refused until it is given a caller here.
func TestCallers_EveryMethodHasOneRule(t *testing.T) {
	t.Parallel()

	rules := Callers()
	served := map[string]bool{}

	for _, m := range sso.Auth_ServiceDesc.Methods {
		name := fullMethod(m.MethodName)
		served[name] = true

		assert.Len(t, rules[name], 1, "%s needs exactly one caller", name)
	}

	for _, s := range sso.Auth_ServiceDesc.Streams {
		t.Errorf("stream %s needs a rule", s.StreamName)
	}

	for name := range rules {
		assert.True(t, served[name], "the rule of %s names no method of auth", name)
	}
}

// The calls only another service makes are closed to the gateway: whoever holds its certificate
// still cannot reset a password or ask who a token belongs to; and the hub calls nothing else.
func TestCallers_ServiceMethodsAreTheHubs(t *testing.T) {
	t.Parallel()

	for m, r := range access {
		assert.Equal(t, r.class == classService, r.caller == callerHub, m)
	}
}

// A method of a player or an ADMIN refuses a gateway call without the login cookies as not logged
// in, before it reads the request or reaches a feature: the features are nil here, so a method
// that reached one would panic.
func TestCallers_PlayersMethodsRefuseAnAnonymousCaller(t *testing.T) {
	t.Parallel()

	srv := New(Deps{})
	ctx := gatewayContext("")

	for _, m := range sso.Auth_ServiceDesc.Methods {
		r := access[m.MethodName]
		// SteamCallback carries the cookies in its body: the gateway's own handler of Steam's
		// answer puts them there, and the body is checked first.
		if r.class != classPlayer && r.class != classAdmin || m.MethodName == "SteamCallback" {
			continue
		}

		_, err := m.Handler(srv, ctx, func(any) error { return nil }, nil)
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: %v", m.MethodName, err)
	}
}

// The listener's services answer the gateway's metadata only: a call straight from another
// process names no cookies and gets no further either.
func TestCallers_PlayersMethodsRefuseACallWithoutMetadata(t *testing.T) {
	t.Parallel()

	srv := New(Deps{})

	for _, m := range sso.Auth_ServiceDesc.Methods {
		if access[m.MethodName].class != classPlayer {
			continue
		}

		_, err := m.Handler(srv, context.Background(), func(any) error { return nil }, nil)
		assert.Contains(t, []codes.Code{codes.Unauthenticated, codes.InvalidArgument}, status.Code(err), "%s: %v", m.MethodName, err)
	}
}
