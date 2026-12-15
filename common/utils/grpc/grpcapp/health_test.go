package grpcapp

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
)

// Every server answers grpc.health.v1: serving while it runs, not serving once it stops.
func TestServer_AnswersHealth(t *testing.T) {
	t.Parallel()

	app := New(slog.New(slog.DiscardHandler), 0, false, time.Second, "", "")

	lis := bufconn.Listen(1 << 20)
	go func() { _ = app.gRPCServer.Serve(lis) }()

	client, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	defer client.Close()

	h := healthpb.NewHealthClient(client)

	res, err := h.Check(context.Background(), &healthpb.HealthCheckRequest{})
	require.NoError(t, err)
	assert.Equal(t, healthpb.HealthCheckResponse_SERVING, res.GetStatus())

	app.health.Shutdown()

	res, err = h.Check(context.Background(), &healthpb.HealthCheckRequest{})
	require.NoError(t, err)
	assert.Equal(t, healthpb.HealthCheckResponse_NOT_SERVING, res.GetStatus())

	app.gRPCServer.Stop()
}
