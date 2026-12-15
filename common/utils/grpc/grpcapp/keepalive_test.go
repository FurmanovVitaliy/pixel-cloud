package grpcapp

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/test/bufconn"
)

// hangAPI serves one stream that lasts until the connection goes, as a station's stream.
type hangAPI struct{ started, ended chan struct{} }

func (h hangAPI) Register(s *grpc.Server) {
	s.RegisterService(&grpc.ServiceDesc{
		ServiceName: "test.Hang",
		HandlerType: (*any)(nil),
		Streams: []grpc.StreamDesc{{
			StreamName: "Hang", ClientStreams: true, ServerStreams: true,
			Handler: func(_ any, stream grpc.ServerStream) error {
				close(h.started)
				<-stream.Context().Done()
				close(h.ended)

				return nil
			},
		}},
	}, nil)
}

// frozenConn stops passing anything once frozen, as a peer whose tunnel is gone: what is
// written is lost and nothing more is read.
type frozenConn struct {
	net.Conn
	mu     sync.Mutex
	frozen bool
	closed chan struct{}
	once   sync.Once
}

func (c *frozenConn) Close() error {
	c.once.Do(func() { close(c.closed) })

	return c.Conn.Close()
}

func (c *frozenConn) freeze() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.frozen = true
}

func (c *frozenConn) isFrozen() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.frozen
}

func (c *frozenConn) Write(p []byte) (int, error) {
	if c.isFrozen() {
		return len(p), nil
	}

	return c.Conn.Write(p)
}

func (c *frozenConn) Read(p []byte) (int, error) {
	if c.isFrozen() {
		<-c.closed
		return 0, net.ErrClosed
	}

	return c.Conn.Read(p)
}

// A peer that stops answering loses its streams within the keepalive's time and timeout,
// instead of keeping them until TCP gives up.
//
//nolint:paralleltest // it changes serverKeepalive, a package variable the parallel tests read
func TestKeepalive_DropsAPeerThatStopsAnswering(t *testing.T) {
	old := serverKeepalive

	serverKeepalive = keepalive.ServerParameters{Time: time.Second, Timeout: 300 * time.Millisecond}

	t.Cleanup(func() { serverKeepalive = old })

	h := hangAPI{started: make(chan struct{}), ended: make(chan struct{})}
	app := New(slog.New(slog.DiscardHandler), 0, false, time.Second, "", "", h)

	lis := bufconn.Listen(1 << 20)
	go func() { _ = app.gRPCServer.Serve(lis) }()

	t.Cleanup(func() { go app.gRPCServer.Stop() })

	var conn *frozenConn

	client, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			c, err := lis.DialContext(ctx)
			conn = &frozenConn{Conn: c, closed: make(chan struct{})}

			return conn, err
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	defer client.Close()

	_, err = client.NewStream(context.Background(), &grpc.StreamDesc{ClientStreams: true, ServerStreams: true}, "/test.Hang/Hang")
	require.NoError(t, err)

	select {
	case <-h.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream did not start")
	}

	conn.freeze()

	select {
	case <-h.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream of a peer that stopped answering is still open")
	}
}
