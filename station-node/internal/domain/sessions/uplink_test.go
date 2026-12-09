package sessions

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUplink_OneSessionGetsWhatItAsks(t *testing.T) {
	t.Parallel()

	u := newUplink(18000)
	a := &videoControl{}

	got, _ := u.share(a, 25000)
	assert.Equal(t, 25000, got, "alone, the browser finds the path's room itself")
}

func TestUplink_SplitsEvenlyAndGivesWhatOneDoesNotAsk(t *testing.T) {
	t.Parallel()

	u := newUplink(18000)
	a, b := &videoControl{}, &videoControl{}

	u.share(a, 12000)
	got, shares := u.share(b, 12000)
	assert.Equal(t, 9000, got)
	assert.Equal(t, 9000, shares[a])

	// The friend through the relay asks 3: the owner may have the rest.
	got, shares = u.share(b, 3000)
	assert.Equal(t, 3000, got)
	assert.Equal(t, 12000, shares[a])

	u.leave(b)

	got, _ = u.share(a, 20000)
	assert.Equal(t, 20000, got, "the other left: alone again")
}

func TestUplink_OffWhenNoBudget(t *testing.T) {
	t.Parallel()

	assert.Nil(t, newUplink(-1))

	var u *uplink

	got, shares := u.share(&videoControl{}, 9000)
	assert.Equal(t, 9000, got)
	assert.Nil(t, shares)
}

// A second player who connects brings the first down at once, not when the first's browser
// asks again.
func TestUplink_ANewSessionSqueezesTheOthers(t *testing.T) {
	t.Parallel()

	u := newUplink(18000)
	open := func() *videoControl {
		dir := t.TempDir()
		v, err := listenVideoControl(dir, 3000, 25000, 60, u)
		require.NoError(t, err)
		t.Cleanup(func() { v.close(); _ = os.RemoveAll(dir) })

		return v
	}

	first, second := open(), open()

	first.setBitrate(16000, "")
	assert.Equal(t, 16000, first.bitrate)

	second.restart()
	assert.Equal(t, 12000, first.bitrate, "squeezed to what the second's start leaves")
	assert.Equal(t, 6000, second.bitrate, "the start of 6 is under the share")

	second.idle()
	first.mu.Lock()
	first.lastBitrate = first.lastBitrate.AddDate(0, 0, -1)
	first.mu.Unlock()
	first.setBitrate(16000, "")
	assert.Equal(t, 16000, first.bitrate, "the second's player left")
}
