package httpapi

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A connection whose network vanished stays attached to the play session until pongWait runs
// out, and the player's new connection is turned away meanwhile: the wait is seconds, not a
// minute.
func TestDefaultKeepAlive_DropsADeadConnectionWithinFifteenSeconds(t *testing.T) {
	t.Parallel()

	assert.LessOrEqual(t, defaultKeepAlive.pongWait, 15*time.Second)
	assert.Less(t, defaultKeepAlive.pingPeriod, defaultKeepAlive.pongWait,
		"a ping goes out before the peer counts as silent")
}
