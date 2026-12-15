package link

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// Each registration tells the station the system's mode; a hub of an older version tells
// none, which is the circle mode.
func TestRegistrationTellsTheMode(t *testing.T) {
	t.Parallel()

	hub := &fakeHub{known: map[string]bool{}, drop: make(chan struct{}), mode: pb.Mode_MODE_STEAM}
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()

	pb.RegisterStationNodeHubServer(srv, hub)
	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	link := NewInterlinkService(slog.New(slog.DiscardHandler), conn, &Config{MaxRetries: 1, RetryInterval: time.Millisecond})

	var told []mode.Mode

	link.OnMode(func(_ context.Context, m mode.Mode) { told = append(told, m) })

	_, err = link.RegisterStation(context.Background(), Location{City: "Poznan"})
	require.NoError(t, err)
	hub.mu.Lock()
	hub.mode = pb.Mode_MODE_CIRCLE
	hub.mu.Unlock()
	require.NoError(t, link.registerAgain(context.Background()))

	assert.Equal(t, []mode.Mode{mode.Steam, mode.Circle}, told)
}
