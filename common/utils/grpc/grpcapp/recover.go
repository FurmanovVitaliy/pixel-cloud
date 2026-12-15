package grpcapp

import (
	"context"
	"log/slog"
	"runtime/debug"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// errPanic answers a call whose handler panicked.
var errPanic = status.Error(codes.Internal, "internal error")

// recoverUnary ends a call whose handler panicked with Internal and logs the stack: one
// broken call must not take the whole process and every other call with it.
// Goroutines a handler starts itself are not covered.
func recoverUnary(log *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (reply any, err error) {
		defer func() {
			if r := recover(); r != nil {
				logPanic(log, info.FullMethod, r)

				reply, err = nil, errPanic
			}
		}()

		return handler(ctx, req)
	}
}

// recoverStream is recoverUnary for streams.
func recoverStream(log *slog.Logger) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		defer func() {
			if r := recover(); r != nil {
				logPanic(log, info.FullMethod, r)

				err = errPanic
			}
		}()

		return handler(srv, ss)
	}
}

func logPanic(log *slog.Logger, method string, r any) {
	log.Error("handler panicked", slog.String("method", method), slog.Any("panic", r), slog.String("stack", string(debug.Stack())))
}
