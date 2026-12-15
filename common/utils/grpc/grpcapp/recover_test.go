package grpcapp

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A handler's panic ends its call with Internal, not the whole process.
func TestRecover_PanicIsInternal(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.DiscardHandler)

	_, err := recoverUnary(log)(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/Call"},
		func(context.Context, any) (any, error) { panic("index out of range") })
	assert.Equal(t, codes.Internal, status.Code(err))

	err = recoverStream(log)(nil, nil, &grpc.StreamServerInfo{FullMethod: "/svc/Stream"},
		func(any, grpc.ServerStream) error { panic("index out of range") })
	assert.Equal(t, codes.Internal, status.Code(err))
}

// A handler that does not panic answers as it does.
func TestRecover_PassesAnswer(t *testing.T) {
	t.Parallel()

	reply, err := recoverUnary(slog.New(slog.DiscardHandler))(context.Background(), nil, &grpc.UnaryServerInfo{},
		func(context.Context, any) (any, error) { return "ok", status.Error(codes.NotFound, "no") })
	assert.Equal(t, "ok", reply)
	assert.Equal(t, codes.NotFound, status.Code(err))
}
