package wrtc

import (
	"testing"

	"github.com/pion/rtcp"
	"github.com/stretchr/testify/assert"
)

// A browser that lost the picture says so with PLI or FIR; reports and NACKs ask for nothing.
func TestWantsKeyframe(t *testing.T) {
	t.Parallel()
	assert.True(t, wantsKeyframe([]rtcp.Packet{&rtcp.ReceiverReport{}, &rtcp.PictureLossIndication{}}))
	assert.True(t, wantsKeyframe([]rtcp.Packet{&rtcp.FullIntraRequest{}}))
	assert.False(t, wantsKeyframe([]rtcp.Packet{&rtcp.ReceiverReport{}, &rtcp.TransportLayerNack{}}))
	assert.False(t, wantsKeyframe(nil))
}
