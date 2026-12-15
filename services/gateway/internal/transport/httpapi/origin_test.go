package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOriginChecker(t *testing.T) {
	t.Parallel()

	check := originChecker([]string{"https://127.0.0.1:3000"})

	for _, tc := range []struct {
		name   string
		origin string
		ok     bool
	}{
		{"allowed origin", "https://127.0.0.1:3000", true},
		{"allowed origin, other case", "HTTPS://127.0.0.1:3000", true},
		{"no origin: not a browser", "", true},
		{"foreign site", "https://evil.example", false},
		{"same host, other port", "https://127.0.0.1:4000", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/play", http.NoBody)
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}

			assert.Equal(t, tc.ok, check(r))
		})
	}
}
