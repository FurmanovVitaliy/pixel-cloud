package gamepad

import (
	"encoding/json"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The ioctl numbers carry the sizes of the kernel's structs: a wrong layout is refused, or worse.
func TestFeedback_KernelLayout(t *testing.T) {
	t.Parallel()

	assert.EqualValues(t, 48, unsafe.Sizeof(ffEffect{}))
	assert.EqualValues(t, 16, unsafe.Offsetof(ffEffect{}.U))
	assert.EqualValues(t, 104, unsafe.Sizeof(ffUpload{}))
	assert.EqualValues(t, 12, unsafe.Sizeof(ffErase{}))
	assert.Equal(t, 104, (uiBeginFFUpload>>16)&0x3fff)
	assert.Equal(t, 12, (uiBeginFFErase>>16)&0x3fff)
}

type sent struct {
	mu   sync.Mutex
	msgs []rumbleMessage
}

func (s *sent) send(data []byte) error {
	var msg rumbleMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.msgs = append(s.msgs, msg)

	return nil
}

func (s *sent) all() []rumbleMessage {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]rumbleMessage(nil), s.msgs...)
}

func TestFeedback_ShortRumbleOnce(t *testing.T) {
	t.Parallel()

	var out sent

	f := newFeedback()
	f.send = out.send
	f.store(0, rumble{strong: 0xffff, weak: 0x8000, length: 200 * time.Millisecond})
	f.play(0, true)

	msgs := out.all()
	require.Len(t, msgs, 1)
	assert.Equal(t, "rumble", msgs[0].Type)
	assert.InDelta(t, 1.0, msgs[0].Strong, 0.001)
	assert.InDelta(t, 0.5, msgs[0].Weak, 0.001)
	assert.InDelta(t, 200, msgs[0].Ms, 5)
	assert.Nil(t, f.timer, "a rumble shorter than the repeat is asked once")
}

// A rumble without an end is asked in chunks, so a lost stop leaves the pad rumbling a chunk.
func TestFeedback_EndlessRumbleInChunksUntilStop(t *testing.T) {
	t.Parallel()

	var out sent

	f := newFeedback()
	f.send = out.send
	f.store(3, rumble{strong: 0x4000})
	f.play(3, true)

	msgs := out.all()
	require.Len(t, msgs, 1)
	assert.Equal(t, int(feedbackChunk/time.Millisecond), msgs[0].Ms)

	f.mu.Lock()
	f.sendLocked() // the repeat
	f.mu.Unlock()
	f.play(3, false)

	msgs = out.all()
	require.Len(t, msgs, 3)
	assert.Equal(t, int(feedbackChunk/time.Millisecond), msgs[1].Ms)
	assert.Equal(t, rumbleMessage{Type: "rumble"}, msgs[2], "stop")
	assert.Nil(t, f.timer)
}

func TestFeedback_UnknownEffectStops(t *testing.T) {
	t.Parallel()

	var out sent

	f := newFeedback()
	f.send = out.send
	f.play(5, true)
	assert.Empty(t, out.all(), "nothing played, nothing to stop")
}
