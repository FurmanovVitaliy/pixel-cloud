package grpcclient

import (
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Handlers read their map of clients while the manager closes: no concurrent map access
// (run with -race).
func TestGetClients_IsSafeWhileClosing(t *testing.T) {
	t.Parallel()

	cm := NewGRPCClientManager(slog.New(slog.DiscardHandler), "", "")
	_, err := cm.GetClient("hub", "127.0.0.1:1", false)
	require.NoError(t, err)

	clients := cm.GetClients()

	var wg sync.WaitGroup

	wg.Go(func() {
		for range 1000 {
			_ = clients["hub"]
		}
	})

	cm.Close()
	wg.Wait()

	assert.Contains(t, clients, "hub", "the handlers' copy is not emptied")
	assert.Empty(t, cm.GetClients())
}
