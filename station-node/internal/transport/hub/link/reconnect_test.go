package link

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// fakeHub registers stations under new names, keeps the command stream of a known station
// open until dropped, and answers NotFound for a name it does not know, as a restarted hub.
type fakeHub struct {
	pb.UnimplementedStationNodeHubServer

	mu      sync.Mutex
	known   map[string]bool
	streams []string // station name of each accepted command stream
	drop    chan struct{}
	n       int
	mode    pb.Mode
}

func (h *fakeHub) RegisterStation(context.Context, *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.n++
	name := fmt.Sprintf("station-%d", h.n)
	h.known[name] = true

	return &pb.RegisterResponse{Success: true, StationName: name, Mode: h.mode}, nil
}

func (h *fakeHub) StreamData(stream pb.StationNodeHub_StreamDataServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}

	h.mu.Lock()
	if !h.known[first.GetStationName()] {
		h.mu.Unlock()
		return status.Error(codes.NotFound, "station not found")
	}

	h.streams = append(h.streams, first.GetStationName())
	drop := h.drop
	h.mu.Unlock()

	select {
	case <-drop:
		return status.Error(codes.Unavailable, "dropped")
	case <-stream.Context().Done():
		return nil
	}
}

func (h *fakeHub) StreamSignalingWebRTC(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error {
	<-stream.Context().Done()
	return nil
}

// dropStreams ends the open command streams; restart also forgets every station name.
func (h *fakeHub) dropStreams(restart bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	close(h.drop)

	h.drop = make(chan struct{})
	if restart {
		h.known = map[string]bool{}
	}
}

func (h *fakeHub) acceptedStreams() []string {
	h.mu.Lock()
	defer h.mu.Unlock()

	return append([]string(nil), h.streams...)
}

func startStation(t *testing.T, hub *fakeHub, onReconnect func()) *Interlink {
	t.Helper()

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

	link := NewInterlinkService(slog.New(slog.DiscardHandler), conn, &Config{
		MaxRetries: 1, RetryInterval: time.Millisecond, SendTimeout: time.Second,
		ReceiveTimeout: time.Second, MaxBackoff: 50 * time.Millisecond,
	})
	link.OnReconnect(func(context.Context) { onReconnect() })

	ctx, cancel := context.WithCancel(context.Background())
	_, err = link.RegisterStation(ctx, Location{City: "Poznan"})
	require.NoError(t, err)
	link.Start(ctx,
		make(chan *Task), make(chan *Command, 10), make(chan *CommandResponse),
		make(chan *WrtcSignalMessage), make(chan *WrtcSignalMessage, 10))
	t.Cleanup(func() {
		cancel()
		link.Wait()
	})

	return link
}

func TestStationReconnectsAfterTheHubDropsTheStream(t *testing.T) {
	t.Parallel()

	hub := &fakeHub{known: map[string]bool{}, drop: make(chan struct{})}

	var reconnects sync.WaitGroup
	reconnects.Add(1)
	startStation(t, hub, reconnects.Done)

	require.Eventually(t, func() bool { return len(hub.acceptedStreams()) == 1 }, 2*time.Second, 5*time.Millisecond)
	hub.dropStreams(false)

	// Same name: the hub still knows the station, its play sessions stay reachable.
	require.Eventually(t, func() bool { return len(hub.acceptedStreams()) == 2 }, 2*time.Second, 5*time.Millisecond)
	require.Equal(t, []string{"station-1", "station-1"}, hub.acceptedStreams())
	reconnects.Wait()
}

func TestStationRegistersAgainWithARestartedHub(t *testing.T) {
	t.Parallel()

	hub := &fakeHub{known: map[string]bool{}, drop: make(chan struct{})}
	link := startStation(t, hub, func() {})

	require.Eventually(t, func() bool { return len(hub.acceptedStreams()) == 1 }, 2*time.Second, 5*time.Millisecond)
	hub.dropStreams(true)

	require.Eventually(t, func() bool { return len(hub.acceptedStreams()) == 2 }, 2*time.Second, 5*time.Millisecond)
	require.Equal(t, []string{"station-1", "station-2"}, hub.acceptedStreams())
	require.Equal(t, "station-2", link.name())
}
