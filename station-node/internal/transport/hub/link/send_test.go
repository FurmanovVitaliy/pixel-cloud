package link

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A send that outlasts its time ends the stream and is waited for: nothing sends on a stream
// the station has moved past.
func TestSendWithin_EndsAStuckSendAndWaitsForIt(t *testing.T) {
	t.Parallel()

	streamCtx, abort := context.WithCancel(context.Background())

	var done atomic.Bool

	err := sendWithin(context.Background(), 10*time.Millisecond, func() error {
		<-streamCtx.Done()
		done.Store(true)

		return streamCtx.Err()
	}, abort)

	require.ErrorIs(t, err, ErrMessageSendFailed)
	assert.True(t, done.Load(), "the send ended before sendWithin returned")
}

// A send that ends in time returns its own result and leaves the stream be.
func TestSendWithin_ReturnsTheSendsResult(t *testing.T) {
	t.Parallel()

	failed := errors.New("stream broken")
	aborted := false

	require.NoError(t, sendWithin(context.Background(), time.Second, func() error { return nil }, func() { aborted = true }))
	require.ErrorIs(t, sendWithin(context.Background(), time.Second, func() error { return failed }, func() { aborted = true }), failed)
	assert.False(t, aborted)
}
