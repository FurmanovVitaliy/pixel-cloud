package link

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDoWithRetry(t *testing.T) {
	t.Parallel()

	calls := 0
	err := doWithRetry(context.Background(), func() error {
		calls++
		if calls < 2 {
			return errors.New("not yet")
		}

		return nil
	}, 5, time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, 2, calls)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = doWithRetry(ctx, func() error { return nil }, 5, time.Millisecond)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestDoWithRetry_StopsAtAPermanentFailure(t *testing.T) {
	t.Parallel()

	refused := errors.New("refused")
	calls := 0
	err := doWithRetry(context.Background(), func() error {
		calls++
		return permanent(refused)
	}, 5, time.Hour)

	require.ErrorIs(t, err, refused)
	assert.Equal(t, "refused", err.Error())
	assert.Equal(t, 1, calls)
}
