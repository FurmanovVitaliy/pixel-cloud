package httpapi

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRoutes covers the routes the gateway serves itself: auth callbacks, signaling, health.
func TestRoutes(t *testing.T) {
	t.Parallel()

	routes := newHandler(discardLog, nil, nil, []string{"https://example.com"}).routes()

	require.Len(t, routes, 5)

	expected := []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/auth/github-callback"},
		{method: http.MethodGet, path: "/auth/steam-callback"},
		{method: http.MethodGet, path: "/play"},
		{method: http.MethodGet, path: "/healthz"},
		{method: http.MethodGet, path: "/readyz"},
	}

	for i, want := range expected {
		require.Equal(t, want.method, routes[i].Method)
		require.Equal(t, want.path, routes[i].Path)
		require.NotNil(t, routes[i].Handler)
	}
}

// originChecker is already covered by origin_test.go (allowed/case-insensitive/foreign/no-origin);
// not duplicated here.
