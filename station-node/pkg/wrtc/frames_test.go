package wrtc

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A frame whose first packet leaves 1.5 usual intervals after the last frame's is late, with its
// RTP timestamp, so the browser's and the encoder's lines of it meet the station's.
func TestFrameClockFindsTheLateFrame(t *testing.T) {
	t.Parallel()

	var f frameClock

	at := time.Unix(1000, 0)
	send := func(ts uint32, gap time.Duration) {
		at = at.Add(gap)
		f.packet(ts, false, at)
		f.packet(ts, true, at.Add(2*time.Millisecond))
	}

	for i := range 10 {
		send(uint32(i)*1500, 16*time.Millisecond)
	}

	s := f.second()
	assert.Equal(t, 10, s.frames)
	assert.Empty(t, s.late)
	assert.Equal(t, 16*time.Millisecond, s.gap[0])
	assert.Equal(t, 2*time.Millisecond, s.spread[2])

	send(15000, 16*time.Millisecond)
	send(16500, 60*time.Millisecond)

	s = f.second()
	require.Len(t, s.late, 1)
	assert.Equal(t, uint32(16500), s.late[0].ts)
	assert.Equal(t, 60*time.Millisecond, s.late[0].gap)
	assert.Equal(t, 2, s.late[0].packets)
}

// A frame without a marker ends where the next timestamp starts.
func TestFrameClockEndsAFrameWithoutMarker(t *testing.T) {
	t.Parallel()

	var f frameClock

	now := time.Unix(1000, 0)
	f.packet(1, false, now)
	f.packet(2, false, now.Add(16*time.Millisecond))
	f.packet(2, true, now.Add(17*time.Millisecond))

	assert.Equal(t, 2, f.second().frames)
}
