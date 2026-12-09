package middleware

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A client cannot choose the address the services see.
func TestDropClientForwarding(t *testing.T) {
	t.Parallel()

	var got http.Header

	h := DropClientForwarding(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Clone() }))
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/games", http.NoBody)
	req.Header.Set("X-Forwarded-For", "192.0.2.1")
	req.Header.Set("X-Real-IP", "192.0.2.1")
	req.Header.Set("Forwarded", "for=192.0.2.1")

	h.ServeHTTP(httptest.NewRecorder(), req)

	for _, name := range []string{"X-Forwarded-For", "X-Real-IP", "Forwarded"} {
		if got.Get(name) != "" {
			t.Errorf("%s reached the handler: %q", name, got.Get(name))
		}
	}
}

// Behind the proxy on the same VPS the client is the address the proxy names; anyone else
// still cannot choose it.
func TestFromProxy(t *testing.T) {
	t.Parallel()

	var got *http.Request

	h := FromProxy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r }))

	for _, tc := range []struct{ name, peer, header, want string }{
		{"the proxy names the client", "127.0.0.1:51000", "203.0.113.7", "203.0.113.7"},
		{"the last address is the proxy's", "127.0.0.1:51000", "192.0.2.1, 203.0.113.7", "203.0.113.7"},
		{"not the proxy", "198.51.100.2:51000", "203.0.113.7", "198.51.100.2"},
		{"the proxy names nothing", "127.0.0.1:51000", "", "127.0.0.1"},
		{"the proxy names garbage", "127.0.0.1:51000", "nonsense", "127.0.0.1"},
		// A peer without a port is not one net/http makes; it stays as it came.
		{"a peer without a port", "127.0.0.1", "203.0.113.7", "127.0.0.1"},
	} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/games", http.NoBody)

		req.RemoteAddr = tc.peer
		if tc.header != "" {
			req.Header.Set("X-Forwarded-For", tc.header)
		}

		req.Header.Set("X-Real-IP", "192.0.2.1")
		h.ServeHTTP(httptest.NewRecorder(), req)

		host, _, err := net.SplitHostPort(got.RemoteAddr)
		if err != nil {
			host = got.RemoteAddr
		}

		if host != tc.want {
			t.Errorf("%s: client %q, want %q", tc.name, got.RemoteAddr, tc.want)
		}

		for _, name := range []string{"X-Forwarded-For", "X-Real-IP", "Forwarded"} {
			if got.Header.Get(name) != "" {
				t.Errorf("%s: %s reached the handler", tc.name, name)
			}
		}
	}
}

// A local run names the configured address as the client, so the hub can place the player.
func TestFixedClientIP(t *testing.T) {
	t.Parallel()

	var got string

	h := FixedClientIP("192.0.2.10")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Get("X-Forwarded-For") }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/games", http.NoBody))

	if got != "192.0.2.10" {
		t.Errorf("X-Forwarded-For = %q", got)
	}
}
