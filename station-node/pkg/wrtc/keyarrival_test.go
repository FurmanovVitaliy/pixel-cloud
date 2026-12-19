package wrtc

import (
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keyRun plays a stream at 60 frames a second through a path, the browser's feedback every 50 ms,
// with no ask of the browser's at all; the encoder makes a key frame at once when it is asked.
type keyRun struct {
	path *pathModel
	// kbps is the encoder's bitrate and keyBytes a key frame's size.
	kbps     func(at time.Duration) int
	keyBytes int
	// keyAt are the key frames made whatever the station asks.
	keyAt []time.Duration
	// deaf tells when the browser's feedback does not reach the station.
	deaf func(at time.Duration) bool
}

// play returns when the station asked key frames.
func (k keyRun) play(t *testing.T, length time.Duration) []time.Duration {
	t.Helper()

	const frame = time.Second / 60

	zero := time.Unix(1_700_000_000, 0)

	var (
		at        time.Duration
		asks      []time.Duration
		makeKey   bool
		transport uint16
		pending   []struct {
			seq uint16
			at  time.Duration
		}
	)

	counts := &resends{mend: func() { asks, makeKey = append(asks, at), true }}
	b := newBrake(nil)
	b.keys = &counts.arrival
	b.clear = func(now time.Time) { counts.pathClear(now) }

	r := &resendsInterceptor{counts: counts, now: func() time.Time { return zero.Add(at) }}
	network := interceptor.RTPWriterFunc(func(h *rtp.Header, payload []byte, _ interceptor.Attributes) (int, error) {
		size := h.MarshalSize() + len(payload)
		b.packet(transport, size, zero.Add(at))
		b.keys.sent(transport, h.SSRC, h.Timestamp, h.SequenceNumber)

		if got, ok := k.path.send(at, size); ok {
			pending = append(pending, struct {
				seq uint16
				at  time.Duration
			}{transport, got})
		}

		transport++

		return size, nil
	})
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, network)
	recorder := twcc.NewRecorder(1)

	var seq uint16

	nextFeedback := 50 * time.Millisecond
	keys := k.keyAt

	for n := uint32(0); at < length; n++ {
		at = time.Duration(n) * frame
		size, head := k.kbps(at)*1000/8/60, []byte{1 << 1, 1, 0} // TRAIL_R

		if makeKey || (len(keys) > 0 && at >= keys[0]) {
			if len(keys) > 0 && at >= keys[0] {
				keys = keys[1:]
			}

			size, head, makeKey = k.keyBytes, []byte{19 << 1, 1, 0}, false // IDR_W_RADL
		}

		for ; size > 0; size -= 1200 {
			_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: n * 1500}, append(head, make([]byte, 1197)...), nil)
			require.NoError(t, err)

			seq++
		}

		for ; at >= nextFeedback; nextFeedback += 50 * time.Millisecond {
			kept := pending[:0]

			for _, p := range pending {
				if p.at <= nextFeedback {
					recorder.Record(1, p.seq, p.at.Microseconds())
				} else {
					kept = append(kept, p)
				}
			}

			pending = kept

			for _, p := range recorder.BuildFeedbackPacket() {
				if fb, ok := p.(*rtcp.TransportLayerCC); ok && (k.deaf == nil || !k.deaf(at)) {
					b.feedback(fb, zero.Add(at))
				}
			}
		}
	}

	return asks
}

func steady(mbit float64) func(time.Duration) float64 {
	return func(time.Duration) float64 { return mbit * 1e6 }
}

// A key frame sent into a stop of the path is lost, and the browser's asks with it: the next one
// leaves as soon as the path is seen back, not 3 s later with the browser's next ask.
func TestKeyFrameLostInAStopIsAskedAgainWhenThePathIsBack(t *testing.T) {
	t.Parallel()

	stop, back := 2*time.Second, 5*time.Second
	stopped := func(at time.Duration) bool { return at >= stop && at < back }
	path := &pathModel{delay: 25 * time.Millisecond, queue: 200 * time.Millisecond, rate: steady(22)}
	run := keyRun{
		path: path, kbps: func(time.Duration) int { return 10_000 }, keyBytes: 90_000,
		keyAt: []time.Duration{0, stop + 800*time.Millisecond}, deaf: stopped,
	}
	// The stop holds one packet to its end and drops what does not fit behind it.
	path.rate = func(at time.Duration) float64 {
		if stopped(at) {
			return 1200 * 8 / (back - at).Seconds()
		}

		return 22e6
	}

	asks := run.play(t, 10*time.Second)

	require.Len(t, asks, 1)
	assert.Greater(t, asks[0], back)
	assert.Less(t, asks[0], back+400*time.Millisecond)
}

// A key frame that came is not asked again, however long the path is clear after it.
func TestKeyFrameThatCameIsNotAskedAgain(t *testing.T) {
	t.Parallel()

	run := keyRun{
		path: &pathModel{delay: 25 * time.Millisecond, queue: 200 * time.Millisecond, rate: steady(25)},
		kbps: func(time.Duration) int { return 10_000 }, keyBytes: 150_000,
		keyAt: []time.Duration{0, 3 * time.Second},
	}

	assert.Empty(t, run.play(t, 10*time.Second))
}

// On a path that fell under the stream a key frame that was lost waits for the queue to go: asked
// each second into the choke, key frames kept it going.
func TestKeyFrameLostInAChokeWaitsForThePathToClear(t *testing.T) {
	t.Parallel()

	fall, cut := 2*time.Second, 5*time.Second
	run := keyRun{
		path: &pathModel{delay: 15 * time.Millisecond, queue: 200 * time.Millisecond, rate: func(at time.Duration) float64 {
			if at < fall {
				return 25e6
			}

			return 3e6
		}},
		kbps: func(at time.Duration) int {
			switch {
			case at < fall:
				return 20_000
			case at < cut:
				return 4_000
			default:
				return 1_500
			}
		},
		keyBytes: 40_000, keyAt: []time.Duration{0, fall + 500*time.Millisecond},
	}

	asks := run.play(t, 8*time.Second)

	require.Len(t, asks, 1)
	assert.Greater(t, asks[0], cut)
	assert.Less(t, asks[0], cut+time.Second)
}

// A loss after the key frame refused within the gap of a choke is mended when the path clears.
func TestLossRefusedInTheGapIsMendedOnAClearPath(t *testing.T) {
	t.Parallel()

	now := time.Unix(100, 0)
	asked := 0
	r := &resends{mend: func() { asked++ }}

	r.keyStarted(1, 3000, now)
	r.lost(7, true, true, now)
	require.Equal(t, 1, asked)

	now = now.Add(100 * time.Millisecond)
	r.keyStarted(1, 6000, now) // the one it asked

	now = now.Add(400 * time.Millisecond)
	r.lost(7, true, true, now) // refused: the gap of a choke
	require.Equal(t, 1, asked)
	assert.False(t, r.pathClear(now), "under a second from the last key frame")

	now = now.Add(700 * time.Millisecond)
	assert.True(t, r.pathClear(now))
	assert.Equal(t, 2, asked)
	assert.False(t, r.pathClear(now.Add(50*time.Millisecond)), "asked already")

	now = now.Add(100 * time.Millisecond)
	r.keyStarted(1, 9000, now)
	assert.False(t, r.pathClear(now.Add(5*time.Second)), "nothing lost since")
}

// A packet of the key frame held back and sent a moment later is lost no more: the picture plays
// from that key frame, and no other is made.
func TestLossWhoseResendWentAfterAllAsksNoKeyFrame(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	asked := 0
	counts := &resends{mend: func() { asked++ }}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)
	write := func(seq uint16) {
		payload := append([]byte{19 << 1, 1, 0}, make([]byte, 1197)...) // IDR_W_RADL
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: 3000}, payload, nil)
		require.NoError(t, err)
	}

	for seq := range uint16(60) {
		write(seq)
	}

	// The key frame came but for packet 5.
	var told []fedBack

	for seq := range uint16(60) {
		counts.arrival.sent(seq, 1, 3000, seq)
		told = append(told, fedBack{seq: seq, received: seq != 5})
	}

	counts.arrival.told(told)

	counts.mendedAt = now // a key frame was just asked: the gap refuses the next

	now = now.Add(100 * time.Millisecond)

	for range 60 { // over the second's share of resends: the last are held back
		write(5)
	}

	require.True(t, counts.arrival.broken())
	require.Zero(t, asked)

	now = now.Add(time.Second) // the next second's share has room

	write(5)

	now = now.Add(time.Second)
	assert.False(t, counts.pathClear(now))
	assert.Zero(t, asked)
}

// A packet asked again while its resend stands in the path's queue is lost no more once the
// feedback tells the resend came.
func TestLossWhoseResendWasOnItsWayIsMended(t *testing.T) {
	t.Parallel()

	k := &keyArrival{}
	k.started(1, 3000)
	k.sent(1, 1, 3000, 10)
	k.told([]fedBack{{seq: 1, received: true}})

	k.sent(2, 1, 6000, 11) // lost
	k.sent(3, 1, 6000, 11) // its resend, in the queue
	k.sent(4, 2, 6000, 11) // FlexFEC's: another stream
	k.gone(11)             // asked again meanwhile, and held back
	k.told([]fedBack{{seq: 2}, {seq: 4, received: true}})
	assert.True(t, k.broken())

	k.told([]fedBack{{seq: 3, received: true}})
	assert.False(t, k.broken())
}

// A key frame is broken by a share of it FlexFEC does not mend; a resend that came mends it, and a
// transport-wide number that came round to another packet says nothing of it.
func TestKeyArrivalCountsWhatCame(t *testing.T) {
	t.Parallel()

	k := &keyArrival{}
	assert.False(t, k.broken())

	k.started(1, 3000)

	for i := range uint16(10) {
		k.sent(100+i, 1, 3000, 10+i)
	}

	k.sent(110, 2, 3000, 10) // FlexFEC's, another stream
	assert.True(t, k.broken())

	var told []fedBack
	for i := range uint16(8) {
		told = append(told, fedBack{seq: 100 + i, received: true})
	}

	k.told(append(told, fedBack{seq: 108}, fedBack{seq: 109}))
	assert.True(t, k.broken(), "two of ten missing")

	k.sent(109, 1, 6000, 40) // the number came round
	k.told([]fedBack{{seq: 109, received: true}})
	assert.True(t, k.broken())

	k.sent(120, 1, 3000, 18) // a resend
	k.told([]fedBack{{seq: 120, received: true}})
	assert.False(t, k.broken(), "one of ten is the resends' to mend")
}
