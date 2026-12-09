package httpapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
)

// healthConn is a client of a gRPC server whose health answers status.
func healthConn(t *testing.T, status healthpb.HealthCheckResponse_ServingStatus) *grpc.ClientConn {
	t.Helper()

	srv := grpc.NewServer()
	h := health.NewServer()
	h.SetServingStatus("", status)
	healthpb.RegisterHealthServer(srv, h)

	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func TestReadyz(t *testing.T) {
	t.Parallel()

	serving := healthConn(t, healthpb.HealthCheckResponse_SERVING)
	stopped := healthConn(t, healthpb.HealthCheckResponse_NOT_SERVING)

	for _, c := range []struct {
		name     string
		clients  map[string]*grpc.ClientConn
		code     int
		notReady []string
	}{
		{"every service serves", map[string]*grpc.ClientConn{"auth": serving, "hub": serving}, http.StatusOK, nil},
		{"one does not", map[string]*grpc.ClientConn{"auth": serving, "hub": stopped}, http.StatusServiceUnavailable, []string{"hub"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			h := newHandler(discardLog, c.clients["auth"], c.clients["hub"], nil)
			rec := httptest.NewRecorder()
			h.Readyz(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", http.NoBody))

			assert.Equal(t, c.code, rec.Code)

			var body struct {
				Ready    bool     `json:"ready"`
				NotReady []string `json:"not_ready"`
			}

			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, c.code == http.StatusOK, body.Ready)
			assert.Equal(t, c.notReady, body.NotReady)
		})
	}
}

func TestHealthz(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	newHandler(discardLog, nil, nil, nil).Healthz(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody))
	assert.Equal(t, http.StatusOK, rec.Code)
}
