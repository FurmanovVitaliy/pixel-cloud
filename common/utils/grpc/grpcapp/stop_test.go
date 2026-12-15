package grpcapp

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
)

// A stream that never ends on its own, as those of the stations and players of the hub,
// does not keep a stopping server alive.
func TestStop_DoesNotWaitForEndlessStreams(t *testing.T) {
	t.Parallel()

	app := New(slog.New(slog.DiscardHandler), 0, false, time.Second, "", "") // its own health Watch is the endless stream
	app.stopTimeout = 100 * time.Millisecond

	lis := bufconn.Listen(1 << 20)
	go func() { _ = app.gRPCServer.Serve(lis) }()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	defer conn.Close()

	watch, err := healthpb.NewHealthClient(conn).Watch(context.Background(), &healthpb.HealthCheckRequest{})
	require.NoError(t, err)

	_, err = watch.Recv()
	require.NoError(t, err)

	stopped := make(chan struct{})

	go func() { app.Stop(); close(stopped) }()

	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop waits for the open stream")
	}
}
