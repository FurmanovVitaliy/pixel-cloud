package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/config"
)

func testServer(h http.Handler, shutdown time.Duration) *Server {
	return NewServer(slog.New(slog.DiscardHandler), config.HTTP{Host: "127.0.0.1", Port: "0", ReadTimeout: time.Minute, ShutdownTimeout: shutdown}, config.TLS{}, h)
}

func listen(t *testing.T) net.Listener {
	t.Helper()

	lis, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	return lis
}

// A request that never ends does not keep a stopping server alive: it is closed after the
// shutdown timeout, and Run says so.
func TestRun_ClosesRequestsThatOutliveTheShutdownTimeout(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	srv := testServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}), 100*time.Millisecond)

	lis := listen(t)
	ctx, cancel := context.WithCancel(t.Context())

	done := make(chan error, 1)
	go func() { done <- srv.serve(ctx, lis) }()
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+lis.Addr().String(), http.NoBody)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}()

	<-started
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(5 * time.Second):
		t.Fatal("Run waits for the endless request")
	}
}

// A server without TLS stops cleanly when its context ends.
func TestRun_WithoutTLSStopsCleanly(t *testing.T) {
	t.Parallel()

	srv := testServer(http.NotFoundHandler(), time.Second)
	lis := listen(t)
	ctx, cancel := context.WithCancel(t.Context())

	done := make(chan error, 1)
	go func() { done <- srv.serve(ctx, lis) }()

	resp, err := http.Get("http://" + lis.Addr().String()) //nolint:noctx // a plain probe of the test server
	require.NoError(t, err)

	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}

// An address the server cannot listen on is Run's error, not a log line.
func TestRun_ReportsAnAddressItCannotListenOn(t *testing.T) {
	t.Parallel()

	lis := listen(t)
	host, port, _ := net.SplitHostPort(lis.Addr().String())

	srv := NewServer(slog.New(slog.DiscardHandler), config.HTTP{Host: host, Port: port, ShutdownTimeout: time.Second}, config.TLS{}, http.NotFoundHandler())
	require.Error(t, srv.Run(t.Context()))
}

// A client that sends its headers slowly is cut off by the header timeout, not kept for the whole
// read timeout.
func TestNewServer_BoundsTheTimeForHeaders(t *testing.T) {
	t.Parallel()

	srv := testServer(http.NotFoundHandler(), time.Second)
	assert.Equal(t, readHeaderTimeout, srv.httpServer.ReadHeaderTimeout)
	assert.Less(t, srv.httpServer.ReadHeaderTimeout, srv.httpServer.ReadTimeout)
}

// Run listens on the configured address and stops with its context.
func TestRun_ListensAndStops(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- testServer(http.NotFoundHandler(), time.Second).Run(ctx) }()

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}

// A certificate the server cannot load ends Run at once with the reason.
func TestRun_TLSWithoutItsCertificate(t *testing.T) {
	t.Parallel()

	srv := NewServer(discardLog, config.HTTP{ShutdownTimeout: time.Second}, config.TLS{CertPath: "/nonexistent/cert.pem", KeyPath: "/nonexistent/key.pem"}, http.NotFoundHandler())
	require.ErrorContains(t, srv.serve(t.Context(), listen(t)), "serve")
}
