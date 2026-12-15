package grpcapp

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func tcp(ip string) net.Addr { return &net.TCPAddr{IP: net.ParseIP(ip), Port: 5555} }

func TestIsPrivatePeer(t *testing.T) {
	t.Parallel()

	for ip, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "10.1.2.3": true, "172.17.0.2": true, "192.168.0.5": true,
		"fd00::1": true, "fe80::1": true,
		"203.0.113.8": false, "172.32.0.1": false, "2001:db8::1": false, "100.64.0.1": false,
	} {
		assert.Equal(t, want, isPrivatePeer(tcp(ip)), ip)
	}

	assert.False(t, isPrivatePeer(&net.UnixAddr{Name: "/tmp/sock", Net: "unix"}))
	assert.False(t, isPrivatePeer(nil))
}

func newPrivateServer() *ServerGRPC {
	return New(slog.New(slog.DiscardHandler), 0, false, time.Second, "", "").PrivateNetworkOnly()
}

func TestPrivateNetworkOnly_RejectsPublicUnaryPeer(t *testing.T) {
	t.Parallel()

	app := newPrivateServer()
	called := false
	handler := func(context.Context, any) (any, error) { called = true; return nil, nil }
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: tcp("203.0.113.8")})

	_, err := app.unaryInterceptor()(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/sso.Auth/Login"}, handler)

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	assert.False(t, called)
}

func TestPrivateNetworkOnly_AllowsPrivateUnaryPeer(t *testing.T) {
	t.Parallel()

	app := newPrivateServer()
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: tcp("172.18.0.5")})

	_, err := app.unaryInterceptor()(ctx, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) { return "ok", nil })

	assert.NoError(t, err)
}

type fakeStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (f fakeStream) Context() context.Context { return f.ctx }

func TestPrivateNetworkOnly_RejectsPublicStreamPeer(t *testing.T) {
	t.Parallel()

	app := newPrivateServer()
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: tcp("198.51.100.4")})

	err := app.streamInterceptor()(nil, fakeStream{ctx: ctx}, &grpc.StreamServerInfo{}, func(any, grpc.ServerStream) error { return nil })

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestServerWithoutFilter_AllowsAnyPeer(t *testing.T) {
	t.Parallel()

	app := New(slog.New(slog.DiscardHandler), 0, false, time.Second, "", "")
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: tcp("203.0.113.8")})

	_, err := app.unaryInterceptor()(ctx, nil, &grpc.UnaryServerInfo{}, func(context.Context, any) (any, error) { return nil, nil })

	assert.NoError(t, err)
}

func TestListenOn_SetsAddress(t *testing.T) {
	t.Parallel()

	app := New(slog.New(slog.DiscardHandler), 44044, false, time.Second, "", "").ListenOn("127.0.0.1")

	assert.Equal(t, "127.0.0.1:44044", app.address())
}
