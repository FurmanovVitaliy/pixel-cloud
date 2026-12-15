package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A known path with a wrong method is 405, an unknown path 404; both in the error JSON.
func TestGatewayMux_RoutingErrors(t *testing.T) {
	t.Parallel()

	mux := newGatewayMux()
	require.NoError(t, mux.HandlePath(http.MethodGet, "/games", func(w http.ResponseWriter, _ *http.Request, _ map[string]string) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		method, path string
		code         int
	}{
		{http.MethodGet, "/games", http.StatusOK},
		{http.MethodDelete, "/games", http.StatusMethodNotAllowed},
		{http.MethodGet, "/nowhere", http.StatusNotFound},
	}

	for _, c := range cases {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), c.method, c.path, http.NoBody))

		assert.Equal(t, c.code, rec.Code, "%s %s", c.method, c.path)

		if c.code != http.StatusOK {
			assert.Contains(t, rec.Header().Get("Content-Type"), "application/json", "%s %s", c.method, c.path)
		}
	}
}
