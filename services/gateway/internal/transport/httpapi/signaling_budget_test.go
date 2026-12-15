package httpapi

import (
	"runtime"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/gateway/internal/transport/httpapi/middleware"
)

// signalingConnBudget is what one open signaling WebSocket may cost the gateway: heap and
// goroutine stacks, its gRPC stream to the hub included. At 10 000 players in play at once one copy
// of the gateway keeps them all within 1 GiB.
const signalingConnBudget = 96 << 10

// heapAndStacks is the memory the process holds for live objects and goroutine stacks.
func heapAndStacks() uint64 {
	runtime.GC()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return m.HeapInuse + m.StackInuse
}

// One open signaling connection stays within its memory budget. Not parallel: it measures the
// whole process.
func TestSignaling_MemoryPerConnection(t *testing.T) { //nolint:paralleltest // it measures the whole process
	if testing.Short() {
		t.Skip("opens hundreds of connections")
	}

	const conns = 500

	// Every connection comes from this test's one address.
	gw, _ := startSignalingGateway(t, nil, defaultKeepAlive, func(h *handler) {
		h.conns = middleware.NewConnLimit(conns, conns)
	})

	before := heapAndStacks()
	clients := make([]*websocket.Conn, 0, conns)

	for range conns {
		ws, _, err := websocket.DefaultDialer.Dial(wsURL(gw), nil) //nolint:bodyclose // an upgraded handshake response has an empty body
		require.NoError(t, err)

		clients = append(clients, ws)
	}

	t.Cleanup(func() {
		for _, ws := range clients {
			_ = ws.Close()
		}
	})

	// Every handler has its stream to the hub by now.
	time.Sleep(500 * time.Millisecond)

	// Both ends of the WebSocket and of the gRPC stream live in this process and are counted: the
	// gateway's own share is less, so the budget holds with room.
	perConn := (heapAndStacks() - before) / conns
	t.Logf("%d KiB per signaling connection, both ends of the WebSocket and of the gRPC stream", perConn>>10)
	require.LessOrEqual(t, perConn, uint64(signalingConnBudget))
}
