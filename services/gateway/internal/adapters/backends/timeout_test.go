package backends

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
)

// deadlineOf runs the interceptor and reports the deadline the call got.
func deadlineOf(ctx context.Context, timeout time.Duration) (time.Time, bool) {
	var (
		got time.Time
		has bool
	)

	_ = callTimeout(timeout)(ctx, "/m", nil, nil, nil, func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		got, has = ctx.Deadline()
		return nil
	})

	return got, has
}

// A proxied call gets the client's timeout, never a later deadline than it had.
func TestCallTimeout(t *testing.T) {
	t.Parallel()

	got, has := deadlineOf(context.Background(), 4*time.Second)
	assert.True(t, has)
	assert.WithinDuration(t, time.Now().Add(4*time.Second), got, 100*time.Millisecond)

	soon, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	got, _ = deadlineOf(soon, 4*time.Second)
	assert.WithinDuration(t, time.Now().Add(time.Second), got, 100*time.Millisecond)

	_, has = deadlineOf(context.Background(), 0)
	assert.False(t, has, "0 adds no deadline")
}
