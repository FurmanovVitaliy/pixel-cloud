package hub

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// The hub may restart at any time: a station waits at most half a minute between attempts to
// come back, not hours.
func TestDefaultConfig_ReconnectsWithinHalfAMinute(t *testing.T) {
	t.Parallel()

	backoff := DefaultConfig().InterlinkConfig.MaxBackoff

	assert.Positive(t, backoff)
	assert.LessOrEqual(t, backoff, 30*time.Second)
}
