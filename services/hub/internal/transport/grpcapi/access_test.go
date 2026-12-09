package grpcapi

import (
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
)

func methods(descs []*grpc.ServiceDesc) []string {
	var names []string

	for _, d := range descs {
		for _, m := range d.Methods {
			names = append(names, "/"+d.ServiceName+"/"+m.MethodName)
		}

		for _, s := range d.Streams {
			names = append(names, "/"+d.ServiceName+"/"+s.StreamName)
		}
	}

	return names
}

// Every method the hub serves has a rule, and every rule is of a method it serves: a method added
// to a proto fails here until someone says who may call it.
func TestAccess_EveryMethodHasARule(t *testing.T) {
	t.Parallel()

	served := methods(slices.Concat(StationServices, GatewayServices, AdminServices))
	for _, m := range served {
		assert.Contains(t, access, m, "a method without a rule")
	}

	for m := range access {
		assert.Contains(t, served, m, "a rule of a method the hub does not serve")
	}
}

// The gateway's listener is the gateway's alone; the stations' and the panel's methods are not on
// it, and every method on it is.
func TestGatewayCallers(t *testing.T) {
	t.Parallel()

	rules := GatewayCallers()

	assert.ElementsMatch(t, methods(GatewayServices), slices.Collect(maps.Keys(rules)))

	for m, callers := range rules {
		assert.Equal(t, []string{callerGateway}, callers, m)
	}
}

// Each listener's methods are of one class family: the stations' are the stations', the panel's
// the owner's, and the gateway's serve players, installers or anyone.
func TestAccess_ClassesFollowTheListener(t *testing.T) {
	t.Parallel()

	for _, m := range methods(StationServices) {
		assert.Equal(t, classStation, access[m].class, m)
	}

	for _, m := range methods(AdminServices) {
		assert.Equal(t, classOwner, access[m].class, m)
	}

	for _, m := range methods(GatewayServices) {
		assert.Contains(t, []class{classPlayer, classInstaller, classAnonymous}, access[m].class, m)
	}
}
