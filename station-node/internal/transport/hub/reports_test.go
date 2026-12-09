package hub

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A report longer than its interval does not start a second one beside it, and the wait for the
// station's goroutines covers the last run.
func TestRunEvery_OneRunAtATime(t *testing.T) {
	t.Parallel()

	var running, most, runs atomic.Int32

	report := func(ctx context.Context) {
		n := running.Add(1)
		defer running.Add(-1)

		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}

		runs.Add(1)

		select {
		case <-time.After(30 * time.Millisecond):
		case <-ctx.Done():
		}
	}

	s := &Station{}
	ctx, cancel := context.WithCancel(context.Background())

	s.wg.Add(1)

	go s.runEvery(ctx, 5*time.Millisecond, report)

	assert.Eventually(t, func() bool { return runs.Load() > 2 }, 5*time.Second, 5*time.Millisecond)
	cancel()
	s.wg.Wait()

	assert.Equal(t, int32(1), most.Load())
	assert.Equal(t, int32(0), running.Load(), "no run outlives the wait")
}
