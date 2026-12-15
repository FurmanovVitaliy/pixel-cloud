package grpcapp

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func hasReflection(a *ServerGRPC) bool {
	for name := range a.gRPCServer.GetServiceInfo() {
		if strings.Contains(name, "reflection") {
			return true
		}
	}

	return false
}

func TestNew_HasNoReflectionByDefault(t *testing.T) {
	t.Parallel()

	app := New(slog.New(slog.DiscardHandler), 0, false, time.Second, "", "")

	assert.False(t, hasReflection(app), "reflection must be opt-in")
}

func TestWithReflection_RegistersReflection(t *testing.T) {
	t.Parallel()

	app := New(slog.New(slog.DiscardHandler), 0, false, time.Second, "", "").WithReflection()

	assert.True(t, hasReflection(app))
}
