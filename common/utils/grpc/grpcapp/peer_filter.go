package grpcapp

import (
	"context"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// isPrivatePeer reports whether the caller connects from loopback, a private network
// (RFC 1918, including Docker networks, and IPv6 unique local) or a link-local address.
func isPrivatePeer(addr net.Addr) bool {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok || tcp == nil {
		return false
	}

	ip := tcp.IP

	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

var errPublicPeer = status.Error(codes.PermissionDenied, "calls are accepted only from private networks")

// allowed checks the caller of ctx when the server accepts private networks only.
func (a *ServerGRPC) allowed(ctx context.Context) error {
	if !a.privateOnly {
		return nil
	}

	p, ok := peer.FromContext(ctx)
	if !ok || !isPrivatePeer(p.Addr) {
		return errPublicPeer
	}

	return nil
}

func (a *ServerGRPC) unaryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if err := a.allowed(ctx); err != nil {
			return nil, err
		}

		if err := a.callerAllowed(ctx, info.FullMethod); err != nil {
			return nil, err
		}

		return handler(ctx, req)
	}
}

func (a *ServerGRPC) streamInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if err := a.allowed(ss.Context()); err != nil {
			return err
		}

		if err := a.callerAllowed(ss.Context(), info.FullMethod); err != nil {
			return err
		}

		return handler(srv, ss)
	}
}
