package app

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcapp"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/config"
)

// noService is a listener with no methods of its own: the test looks at reflection, not at auth.
type noService struct{}

func (noService) Register(*grpc.Server) {}

// Reflection is on only for a local or dev run. Production must not publish the schema.
func TestMainServer_ReflectionOnlyOutsideProd(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		env        string
		reflection bool
	}{
		{name: "prod", env: "prod", reflection: false},
		{name: "local", env: "local", reflection: true},
		{name: "dev", env: "dev", reflection: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, err := mainServer(slog.New(slog.DiscardHandler), &config.Config{
				Env:  tc.env,
				GRPC: config.GRPC{Timeout: time.Second},
			}, noService{})
			require.NoError(t, err)
			assert.Equal(t, tc.reflection, serverReflects(server), tc.name)
		})
	}
}

func serverReflects(server *grpcapp.ServerGRPC) bool {
	for name := range server.ServiceInfo() {
		if strings.Contains(name, "reflection") {
			return true
		}
	}

	return false
}
