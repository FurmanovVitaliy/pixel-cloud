package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func from(addr string) *http.Request {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/play", http.NoBody)
	r.RemoteAddr = addr

	return r
}

// One address gets its share and no more; another address still gets in; a closed connection
// gives its place back, once.
func TestConnLimit_PerAddress(t *testing.T) {
	t.Parallel()

	l := NewConnLimit(2, 100)

	first, ok := l.Acquire(from("203.0.113.1:1000"))
	require.True(t, ok)

	_, ok = l.Acquire(from("203.0.113.1:1001"))
	require.True(t, ok)

	_, ok = l.Acquire(from("203.0.113.1:1002"))
	assert.False(t, ok, "a third from the same address")

	_, ok = l.Acquire(from("[2001:db8::1]:1000"))
	assert.True(t, ok, "another address")

	first()
	first()

	_, ok = l.Acquire(from("203.0.113.1:1003"))
	assert.True(t, ok, "the place given back")

	_, ok = l.Acquire(from("203.0.113.1:1004"))
	assert.False(t, ok, "released once, not twice")
}

// The copy as a whole holds no more than total, whatever the addresses.
func TestConnLimit_Total(t *testing.T) {
	t.Parallel()

	l := NewConnLimit(10, 2)

	a, _ := l.Acquire(from("203.0.113.1:1"))
	_, _ = l.Acquire(from("203.0.113.2:1"))

	_, ok := l.Acquire(from("203.0.113.3:1"))
	assert.False(t, ok)

	a()

	_, ok = l.Acquire(from("203.0.113.3:1"))
	assert.True(t, ok)
	assert.Len(t, l.open, 2, "an address with nothing open leaves the table")
}
