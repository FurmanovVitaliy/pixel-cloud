package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// An address quiet for ten minutes is forgotten: its bucket is full again.
func TestLimiter_ForgetsQuietAddresses(t *testing.T) {
	t.Parallel()

	l := &limiter{every: 0, burst: 1, clients: map[string]*client{}}
	start := time.Now()

	assert.True(t, l.allow("a", start))
	assert.False(t, l.allow("a", start), "a bucket of one, never refilled")

	assert.True(t, l.allow("a", start.Add(11*time.Minute)), "forgotten and given a new bucket")
	assert.Len(t, l.clients, 1)
}

// Past maxClients the new addresses share one overflow bucket, and the known ones keep theirs.
func TestLimiter_OverflowBucket(t *testing.T) {
	t.Parallel()

	l := &limiter{every: 0, burst: 1, clients: map[string]*client{}}
	now := time.Now()
	l.swept = now

	for i := range maxClients {
		l.clients[strconv.Itoa(i)] = &client{seen: now}
	}

	for range 10 {
		assert.True(t, l.allow("new", now), "ten clients' worth")
	}

	assert.False(t, l.allow("another new", now), "the overflow bucket is shared")
	assert.Len(t, l.clients, maxClients)
}

// The bucket of an address the server cannot split is the address as it came.
func TestClientAddress_Unusual(t *testing.T) {
	t.Parallel()

	for addr, want := range map[string]string{
		"203.0.113.1:5000":        "203.0.113.1",
		"[::ffff:203.0.113.1]:80": "203.0.113.1",
		"no-port":                 "no-port",
		"host.example:80":         "host.example",
	} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/auth/login", http.NoBody)
		r.RemoteAddr = addr
		assert.Equal(t, want, clientAddress(r), addr)
	}
}
