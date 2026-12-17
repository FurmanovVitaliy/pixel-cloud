package sessions

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The station's brake cuts the encoder at once, under the browser's last request, and holds the
// browser's requests under it a while: the page hears the fall a second or two later.
func TestVideoControl_BrakeCutsAtOnceAndHoldsTheRequestsUnderIt(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	v, err := listenVideoControl(dir, 1000, 25000, 60, nil)
	require.NoError(t, err)
	t.Cleanup(func() { v.close(); _ = os.RemoveAll(dir) })

	v.setBitrate(20000, "")
	require.Equal(t, 20000, v.bitrate)

	v.brake(2400)
	assert.Equal(t, 2400, v.bitrate, "at once, though the last change was just now")

	v.mu.Lock()
	v.lastBitrate = v.lastBitrate.Add(-time.Second)
	v.mu.Unlock()
	v.setBitrate(18000, "")
	assert.Equal(t, 2400, v.bitrate, "the browser has not heard the fall yet")

	v.brake(5000)
	assert.Equal(t, 2400, v.bitrate, "the brake only lowers")

	v.mu.Lock()
	v.brakeAt = time.Now().Add(-brakeHold - 5*time.Second)
	v.lastBitrate = v.lastBitrate.Add(-time.Second)
	v.mu.Unlock()
	v.setBitrate(18000, "")
	toKnee := math.Log(1/brakeDelivered) / math.Log(brakeRise)
	want := 2400 / brakeDelivered * math.Pow(brakeNearRise, brakeNear.Seconds()) * math.Pow(brakeRise, 5-toKnee-brakeNear.Seconds())
	assert.InDelta(t, want, v.bitrate, 2, "fast to the knee, carefully over it, then fast again")

	v.mu.Lock()
	v.brakeAt = time.Now().Add(-brakeHold - time.Minute)
	v.lastBitrate = v.lastBitrate.Add(-time.Second)
	v.mu.Unlock()
	v.setBitrate(4000, "")
	assert.Equal(t, 4000, v.bitrate, "risen to the station's most, the ceiling is gone")
	assert.Zero(t, v.brakeKbps)

	v.brake(2000)
	v.mu.Lock()
	v.lastBitrate = v.lastBitrate.Add(-time.Second)
	v.mu.Unlock()
	v.setBitrate(1500, "")
	v.mu.Lock()
	v.lastBitrate = v.lastBitrate.Add(-time.Second)
	v.mu.Unlock()
	v.setBitrate(12000, "")
	assert.Equal(t, 2000, v.bitrate, "a request under the ceiling does not take it away")
}

// A queue on the path steps the ceiling down, at most once in brakeStepGap; the knee goes with it.
func TestVideoControl_QueueStepsTheCeilingDown(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	v, err := listenVideoControl(dir, 1000, 25000, 60, nil)
	require.NoError(t, err)
	t.Cleanup(func() { v.close(); _ = os.RemoveAll(dir) })

	v.setBitrate(20000, "")
	v.brake(2000)

	v.mu.Lock()
	v.brakeAt = time.Now().Add(-brakeHold - 3*time.Second)
	v.mu.Unlock()

	v.pathQueue(brakeQueueStand / 2)
	v.mu.Lock()
	assert.Equal(t, 2000, v.brakeKbps, "a short queue leaves it rising")
	before, _ := v.brakeCeiling(time.Now())
	v.mu.Unlock()

	v.pathQueue(2 * brakeQueueStand)
	v.pathQueue(2 * brakeQueueStand)
	v.mu.Lock()
	after, on := v.brakeCeiling(time.Now())
	knee := v.brakeKnee
	v.mu.Unlock()
	assert.True(t, on)
	assert.InDelta(t, float64(before)*brakeStepDown, after, 2, "one step down, not two")
	assert.InDelta(t, after, knee, 2)
}

// A path that stops altogether delivers next to nothing: the brake cuts no lower than the
// session's least, and says what it cut to; a brake that does not cut says 0.
func TestVideoControl_BrakeCutsNoLowerThanTheLeast(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	v, err := listenVideoControl(dir, 3000, 25000, 60, nil)
	require.NoError(t, err)
	t.Cleanup(func() { v.close(); _ = os.RemoveAll(dir) })

	v.setBitrate(17000, "")
	require.Equal(t, 17000, v.bitrate)

	assert.Equal(t, 3000, v.brake(1150))
	assert.Equal(t, 3000, v.bitrate)
	assert.Equal(t, 0, v.brake(1150), "already there")
}
