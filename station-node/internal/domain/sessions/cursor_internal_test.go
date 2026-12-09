package sessions

import (
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The helper's cursor line becomes the page's message; anything out of bounds is dropped: the
// container is not trusted.
func TestParseCursorLine(t *testing.T) {
	t.Parallel()

	msg, ok := parseCursorLine("c 1360 740 2560 1440 1")
	require.True(t, ok)
	assert.JSONEq(t, `{"type":"cursor","x":1360,"y":740,"w":2560,"h":1440,"shown":true}`, string(msg))

	msg, ok = parseCursorLine("c 0 0 1920 1080 0")
	require.True(t, ok)
	assert.JSONEq(t, `{"type":"cursor","x":0,"y":0,"w":1920,"h":1080,"shown":false}`, string(msg))

	for _, line := range []string{
		"", "c", "c 1 2 3 4", "x 1 2 30 40 1", "c 1 2 30 40 2", "c -1 2 30 40 1", "c 30 2 30 40 1",
		"c 1 40 30 40 1", "c 0 0 0 40 1", "c 0 0 20000 40 1", "c a 2 30 40 1", "c 1 2 30 40 1 7",
	} {
		_, ok := parseCursorLine(line)
		assert.False(t, ok, line)
	}
}

// The helper's lines reach the relay through the text socket, and the relay gives the page of a
// stream the last cursor as soon as its channel opens, then each new one.
func TestCursorRelay(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	relay := &cursorRelay{}

	text, err := listenText(dir, relay)
	require.NoError(t, err)
	t.Cleanup(text.close)

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "unix", filepath.Join(dir, TextSocketName))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	_, err = conn.Write([]byte("c 10 20 1920 1080 1\nc junk\n"))
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		relay.mu.Lock()
		defer relay.mu.Unlock()

		return relay.last != nil
	}, time.Second, 5*time.Millisecond)

	var (
		mu   sync.Mutex
		got  []string
		send = func(data []byte) error {
			mu.Lock()
			defer mu.Unlock()

			got = append(got, string(data))

			return nil
		}
	)

	relay.open(send)

	_, err = conn.Write([]byte("c 11 20 1920 1080 0\n"))
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()

		return len(got) == 2
	}, time.Second, 5*time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	assert.JSONEq(t, `{"type":"cursor","x":10,"y":20,"w":1920,"h":1080,"shown":true}`, got[0])
	assert.JSONEq(t, `{"type":"cursor","x":11,"y":20,"w":1920,"h":1080,"shown":false}`, got[1])

	var none *cursorRelay
	none.line("c 1 1 2 2 1")
	none.open(send)
}

// A container that floods the socket gives the page a cursor a frame at most, the newest last.
func TestCursorRelayFlood(t *testing.T) {
	t.Parallel()

	var (
		mu   sync.Mutex
		got  []string
		send = func(data []byte) error {
			mu.Lock()
			defer mu.Unlock()

			got = append(got, string(data))

			return nil
		}
	)

	relay := &cursorRelay{}
	relay.open(send)

	start := time.Now()

	for i := range 1000 {
		relay.line(fmt.Sprintf("c %d 0 1920 1080 1", i))
	}

	elapsed := time.Since(start)

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()

		return len(got) > 0 && strings.Contains(got[len(got)-1], `"x":999`)
	}, time.Second, 5*time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	assert.LessOrEqual(t, len(got), 2+int(elapsed/cursorGap), "a cursor a frame at most")
}
