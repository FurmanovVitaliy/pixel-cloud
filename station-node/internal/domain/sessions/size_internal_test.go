package sessions

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A session renders 1440p only for a screen that has as many pixels and a station that allows
// it; any other keeps the station's size.
func TestSizeFor(t *testing.T) {
	t.Parallel()

	off := VideoConfig{Width: 1920, Height: 1080, MaxHeight: 1080}
	on := VideoConfig{Width: 1920, Height: 1080, MaxHeight: 1440}

	size := func(c VideoConfig, w, h int) [2]int {
		sw, sh := c.sizeFor(w, h)
		return [2]int{sw, sh}
	}

	assert.Equal(t, [2]int{1920, 1080}, size(off, 3840, 2160), "the station did not allow it")
	assert.Equal(t, [2]int{2560, 1440}, size(on, 3840, 2160))
	assert.Equal(t, [2]int{2560, 1440}, size(on, 2560, 1440))
	assert.Equal(t, [2]int{2560, 1440}, size(on, 1440, 2560), "a screen turned upright")
	assert.Equal(t, [2]int{1920, 1080}, size(on, 1920, 1080))
	assert.Equal(t, [2]int{2560, 1440}, size(on, 2732, 2048), "an iPad Pro has the pixels too")
	assert.Equal(t, [2]int{1920, 1080}, size(on, 2560, 1080), "wide, but not 1440 high")
	assert.Equal(t, [2]int{1920, 1080}, size(on, 0, 0), "unknown")
}
