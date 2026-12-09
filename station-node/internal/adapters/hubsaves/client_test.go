package hubsaves

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// memHub is the hub's side of the two RPCs, in memory.
type memHub struct {
	pb.UnimplementedStationNodeHubServer
	mu       sync.Mutex
	data     map[string][]byte
	archives map[string]uint64
	version  int64
}

// named checks the station names itself the way the hub expects.
func named(ctx context.Context) error {
	md, _ := metadata.FromIncomingContext(ctx)
	if v := md.Get("x-station-name"); len(v) == 0 || v[0] != "station-1" {
		return status.Error(codes.PermissionDenied, "unnamed station")
	}

	return nil
}

func (h *memHub) PutSaves(stream pb.StationNodeHub_PutSavesServer) error {
	if err := named(stream.Context()); err != nil {
		return err
	}

	var (
		user string
		buf  bytes.Buffer
	)

	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return err
		}

		if chunk.GetUser() != "" {
			user = chunk.GetUser()

			h.mu.Lock()
			h.archives[user] = chunk.GetArchiveVersion()
			h.mu.Unlock()
		}

		buf.Write(chunk.GetData())
	}

	h.mu.Lock()
	h.version++
	h.data[user] = buf.Bytes()
	v := h.version
	h.mu.Unlock()

	return stream.SendAndClose(&pb.SavesStored{Version: v})
}

func (h *memHub) GetSaves(req *pb.SavesRequest, stream pb.StationNodeHub_GetSavesServer) error {
	if err := named(stream.Context()); err != nil {
		return err
	}

	h.mu.Lock()
	data, ok := h.data[req.GetUser()]
	archive := h.archives[req.GetUser()]
	v := h.version
	h.mu.Unlock()

	if !ok || v <= req.GetHaveVersion() {
		return stream.Send(&pb.SavesChunk{UpToDate: true, Version: v})
	}

	for i := 0; i < len(data); i += chunkSize {
		end := min(i+chunkSize, len(data))

		chunk := &pb.SavesChunk{Data: data[i:end]}
		if i == 0 {
			chunk.Version, chunk.ArchiveVersion = v, archive
		}

		if err := stream.Send(chunk); err != nil {
			return err
		}
	}

	return nil
}

// A copy larger than a chunk goes to the hub and comes back the same.
func TestClient_PutGet(t *testing.T) {
	t.Parallel()

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()

	pb.RegisterStationNodeHubServer(srv, &memHub{data: map[string][]byte{}, archives: map[string]uint64{}})
	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	c := New(conn, func() string { return "station-1" })
	ctx := context.Background()

	copyData := bytes.Repeat([]byte("save!"), chunkSize) // five chunks
	version, err := c.Put(ctx, "user_1", 7, bytes.NewReader(copyData))
	require.NoError(t, err)
	assert.Equal(t, int64(1), version)

	var got bytes.Buffer

	// The archive version the copy is sealed as goes there and back.
	v, archive, upToDate, err := c.Get(ctx, "user_1", 0, &got)
	require.NoError(t, err)
	assert.False(t, upToDate)
	assert.Equal(t, int64(1), v)
	assert.Equal(t, uint64(7), archive)
	assert.Equal(t, copyData, got.Bytes())

	got.Reset()
	_, _, upToDate, err = c.Get(ctx, "user_1", 1, &got)
	require.NoError(t, err)
	assert.True(t, upToDate)
	assert.Zero(t, got.Len())

	// An empty copy is still a copy with the user's name.
	_, err = c.Put(ctx, "user_2", 1, bytes.NewReader(nil))
	require.NoError(t, err)
}
