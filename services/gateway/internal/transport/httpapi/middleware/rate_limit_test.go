package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A client that guesses codes is stopped; another client and other routes are not.
func TestRateLimit(t *testing.T) {
	t.Parallel()

	h := RateLimit(3)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	do := func(method, path, addr string) int {
		r := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w.Code
	}

	for range 3 {
		assert.Equal(t, http.StatusOK, do(http.MethodPost, "/auth/login", "203.0.113.1:5000"))
	}

	assert.Equal(t, http.StatusTooManyRequests, do(http.MethodPost, "/stations/enroll", "203.0.113.1:5001"), "one bucket for all the limited routes")
	assert.Equal(t, http.StatusOK, do(http.MethodPost, "/auth/login", "203.0.113.2:5000"))
	assert.Equal(t, http.StatusOK, do(http.MethodPost, "/play", "203.0.113.1:5000"))
	assert.Equal(t, http.StatusOK, do(http.MethodGet, "/auth/me", "203.0.113.1:5000"))

	// The addresses of one IPv6 /64 share a bucket.
	for i := range 3 {
		assert.Equal(t, http.StatusOK, do(http.MethodPost, "/auth/login", fmt.Sprintf("[2001:db8::%d]:5000", i+1)))
	}

	assert.Equal(t, http.StatusTooManyRequests, do(http.MethodPost, "/auth/login", "[2001:db8::99]:5000"))
	assert.Equal(t, http.StatusOK, do(http.MethodPost, "/auth/login", "[2001:db8:1::1]:5000"))
}

// Writes of any route count against the address; reads and preflights do not.
func TestWriteLimit(t *testing.T) {
	t.Parallel()

	h := WriteLimit(2)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	do := func(method, path string) int {
		r := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
		r.RemoteAddr = "203.0.113.1:5000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w.Code
	}

	assert.Equal(t, http.StatusOK, do(http.MethodPost, "/play"))
	assert.Equal(t, http.StatusOK, do(http.MethodDelete, "/play/keys/devices/1"))
	assert.Equal(t, http.StatusTooManyRequests, do(http.MethodPost, "/play/end"))

	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		assert.Equal(t, http.StatusOK, do(m, "/games"), m)
	}
}
