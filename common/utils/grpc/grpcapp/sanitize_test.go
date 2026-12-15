package grpcapp

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

// failAPI is a service whose one method fails with an error the client must not read.
type failAPI struct{ err error }

func (f failAPI) Register(s *grpc.Server) {
	s.RegisterService(&grpc.ServiceDesc{
		ServiceName: "test.Fail",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Do",
			Handler: func(_ any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				in := new(emptypb.Empty)
				if err := dec(in); err != nil {
					return nil, err
				}

				handler := func(context.Context, any) (any, error) { return nil, f.err }

				return interceptor(ctx, in, &grpc.UnaryServerInfo{FullMethod: "/test.Fail/Do"}, handler)
			},
		}},
	}, f)
}

// An error a handler did not mean for the client reaches it as Internal with a generic message,
// and the server's log has the error itself.
func TestServer_KeepsAnInternalErrorFromTheClient(t *testing.T) {
	t.Parallel()

	var logged bytes.Buffer

	app := New(slog.New(slog.NewJSONHandler(&logged, nil)), 0, false, time.Second, "", "",
		failAPI{err: errors.New("pq: relation \"users\" violates users_email_key")})

	lis := bufconn.Listen(1 << 20)
	go func() { _ = app.gRPCServer.Serve(lis) }()

	t.Cleanup(app.gRPCServer.Stop)

	client, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	defer client.Close()

	err = client.Invoke(context.Background(), "/test.Fail/Do", &emptypb.Empty{}, &emptypb.Empty{})

	st := status.Convert(err)
	assert.Equal(t, codes.Internal, st.Code())
	assert.NotContains(t, st.Message(), "users_email_key")
	assert.Contains(t, logged.String(), "users_email_key")
}
