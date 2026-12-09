package redis_test

import (
	"context"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A caller gets max calls a window, then waits out the rest of it; another caller is counted
// apart.
func TestLimit(t *testing.T) {
	t.Parallel()

	_, client := newStorage(t)
	ctx := context.Background()
	limit := redis.NewLimit(client, "test", 2, time.Minute)

	for range 2 {
		wait, err := limit.Allow(ctx, "alice")
		require.NoError(t, err)
		assert.Zero(t, wait)
	}

	wait, err := limit.Allow(ctx, "alice")
	require.NoError(t, err)
	assert.Greater(t, wait, 50*time.Second)
	assert.LessOrEqual(t, wait, time.Minute)

	wait, err = limit.Allow(ctx, "bob")
	require.NoError(t, err)
	assert.Zero(t, wait)

	short := redis.NewLimit(client, "short", 1, 50*time.Millisecond)
	_, err = short.Allow(ctx, "alice")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		w, allowErr := short.Allow(ctx, "alice")
		return allowErr == nil && w == 0
	}, 2*time.Second, 20*time.Millisecond, "the window ends")
}
