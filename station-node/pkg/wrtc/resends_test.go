package wrtc

import (
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/flexfec"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A sequence number sent again is a resend, a packet of another SSRC on the video stream is
// FlexFEC or RTX, and audio is not counted.
func TestResendsCountsWhatLeaves(t *testing.T) {
	t.Parallel()

	counts := &resends{}
	chain := interceptor.NewChain([]interceptor.Interceptor{&othersInterceptor{counts: counts}, &resendsInterceptor{counts: counts}})
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })

	video := chain.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)

	headers := []rtp.Header{
		{SSRC: 1, SequenceNumber: 10},
		{SSRC: 1, SequenceNumber: 11},
		{SSRC: 1, SequenceNumber: 10},
		{SSRC: 2, SequenceNumber: 500},
	}
	for _, h := range headers {
		_, err := video.Write(&h, make([]byte, 100), nil)
		require.NoError(t, err)
	}

	audio := chain.BindLocalStream(&interceptor.StreamInfo{SSRC: 3, MimeType: "audio/opus"}, sink)
	_, err := audio.Write(&rtp.Header{SSRC: 3, SequenceNumber: 10}, make([]byte, 100), nil)
	require.NoError(t, err)

	c := counts.second()
	assert.Equal(t, []int64{2, 1, 1}, []int64{c.original, c.resent, c.other})
	assert.Equal(t, int64(112), c.resentB)
	assert.Equal(t, videoSecond{}, counts.second(), "a second starts from nothing")
}

// A number half the sequence space back is new again: it came round.
func TestResendsForgetsWhatCameRound(t *testing.T) {
	t.Parallel()

	counts := &resends{}
	r := &resendsInterceptor{counts: counts}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H264"}, sink)

	for _, seq := range []uint16{5, 5 + 1<<15, 5} {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq}, nil, nil)
		require.NoError(t, err)
	}

	c := counts.second()
	assert.Equal(t, []int64{3, 0}, []int64{c.original, c.resent})
}

// A number skipped on the way from the encoder leaves no mark half the space ahead: the packet that
// comes round to that number goes as new, not held back as a late resend of the last round's
// (one such packet held would lose its frame, and the picture would stand 3 s for a key frame).
func TestResendsSendANumberAheadAfterASkippedOne(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	counts := &resends{}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}

	var written []uint16

	sink := interceptor.RTPWriterFunc(func(h *rtp.Header, _ []byte, _ interceptor.Attributes) (int, error) {
		written = append(written, h.SequenceNumber)
		return 0, nil
	})
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)
	write := func(seq uint16) {
		now = now.Add(time.Millisecond)
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq}, make([]byte, 100), nil)
		require.NoError(t, err)
	}

	// A whole round of numbers, then the next one with 100 skipped, up to half the space past it.
	for seq := range 1 << 16 {
		write(uint16(seq))
	}

	const skipped = 100

	for seq := range skipped + 1<<15 + 10 {
		if seq != skipped {
			write(uint16(seq))
		}
	}

	written = written[1<<16:]
	assert.Contains(t, written, uint16(skipped+1<<15))
	assert.Zero(t, counts.held.Load())
	assert.Zero(t, counts.resent.Load())
}

// What the browser asks: each packet a NACK names, and each PLI or FIR.
func TestResendsCountsWhatIsAsked(t *testing.T) {
	t.Parallel()

	counts := &resends{}
	r := &resendsInterceptor{counts: counts}
	raw, err := rtcp.Marshal([]rtcp.Packet{
		&rtcp.TransportLayerNack{MediaSSRC: 1, Nacks: []rtcp.NackPair{{PacketID: 100, LostPackets: 0b101}}},
		&rtcp.PictureLossIndication{MediaSSRC: 1},
	})
	require.NoError(t, err)

	reader := r.BindRTCPReader(interceptor.RTCPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
		return copy(b, raw), a, nil
	}))
	_, _, err = reader.Read(make([]byte, 1500), nil)
	require.NoError(t, err)

	c := counts.second()
	assert.Equal(t, int64(3), c.nackAsked)
	assert.Equal(t, int64(1), c.keyFramesAsked)
}

// A resend later than resendMaxAge, or over resendShare of the last second's video, is held back
// and counted; what fits goes on.
func TestResendsHoldsBackLateAndTooManyResends(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	counts := &resends{}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}

	var written []uint16

	sink := interceptor.RTPWriterFunc(func(h *rtp.Header, _ []byte, _ interceptor.Attributes) (int, error) {
		written = append(written, h.SequenceNumber)
		return 0, nil
	})
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)
	write := func(seq uint16, size int) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq}, make([]byte, size), nil)
		require.NoError(t, err)
	}

	// A second of video: 1000 packets of 1000 bytes and their headers, a millisecond apart.
	for seq := range uint16(1000) {
		write(seq, 1000)

		now = now.Add(time.Millisecond)
	}

	// The next second: its first packet, then a resend of the first second's — its frame is gone.

	write(1000, 1000)
	write(0, 1000)

	assert.NotContains(t, written[1001:], uint16(0))

	// Fresh resends: only 30 % of last second's ~1 MB go.
	now = now.Add(100 * time.Millisecond)

	for range 400 {
		write(1000, 1000)
	}

	c := counts.second()
	assert.Equal(t, int64(0.3*1000*1012)/1012, c.resent)
	assert.Equal(t, int64(401)-c.resent, c.held)
}

// A cut of the encoder lowers the resends within a quarter second: they follow the video of the last
// quarter when it is less than the last second's.
func TestResendsFollowACutOfTheEncoder(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	counts := &resends{}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"},
		interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil }))
	write := func(seq uint16, size int) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq}, make([]byte, size), nil)
		require.NoError(t, err)
	}

	// A second at 1000 packets, then a quarter at a tenth of it: the encoder was cut.
	seq := uint16(0)
	for range 1000 {
		write(seq, 1000)
		seq++
		now = now.Add(time.Millisecond)
	}

	for range 25 {
		write(seq, 1000)
		seq++
		now = now.Add(10 * time.Millisecond)
	}

	// Resends of the newest packet now: 30 % of 100 packets a second, under the floor of 64 KiB.
	for range 400 {
		write(seq-1, 1000)
	}

	c := counts.second()
	assert.Equal(t, int64(resendFloorBytes)/1012, c.resent)
	assert.Equal(t, 400-c.resent, c.held)
}

// An asked packet the responder's buffer no longer holds, or one never sent, is missed; the age of
// the oldest asked is kept.
func TestResendsCountsAskedPacketsGoneFromTheBuffer(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	counts := &resends{}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)

	const sent = responderPackets + 1000

	for seq := range uint16(sent) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq}, make([]byte, 10), nil)
		require.NoError(t, err)

		now = now.Add(time.Millisecond)
	}

	// The newest is sent-1: in is the oldest still in the buffer, out just gone, and one never sent.
	in, out := uint16(sent-responderPackets), uint16(sent-responderPackets-1)
	raw, err := rtcp.Marshal([]rtcp.Packet{&rtcp.TransportLayerNack{MediaSSRC: 1, Nacks: []rtcp.NackPair{
		{PacketID: in}, {PacketID: out}, {PacketID: sent + 500},
	}}})
	require.NoError(t, err)

	reader := r.BindRTCPReader(interceptor.RTCPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
		return copy(b, raw), a, nil
	}))
	_, _, err = reader.Read(make([]byte, 1500), nil)
	require.NoError(t, err)

	c := counts.second()
	assert.Equal(t, int64(3), c.nackAsked)
	assert.Equal(t, int64(2), c.nackMissed)
	assert.Equal(t, time.Duration(sent-int(out))*time.Millisecond, c.nackOldest)
}

// A key frame that leaves tells how long after the first unanswered packet and the first ask; the
// next one without a wait tells none.
func TestResendsTimesTheKeyFrameAfterAnUnansweredPacket(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	counts := &resends{}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H264"}, sink)

	// pion binds the stream with the H.264 track it starts with; chooseCodec then puts H.265 in.
	counts.mime.Store("video/H265")

	idr := []byte{19 << 1, 1, 0}  // IDR_W_RADL
	trail := []byte{1 << 1, 1, 0} // TRAIL_R
	write := func(seq uint16, ts uint32, payload []byte) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: ts, Marker: true}, payload, nil)
		require.NoError(t, err)
	}

	write(0, 0, trail)

	now = now.Add(600 * time.Millisecond)

	write(0, 0, trail) // a resend too late: held

	now = now.Add(300 * time.Millisecond)
	counts.keyFrames.asked(now)

	now = now.Add(100 * time.Millisecond)

	write(1, 3000, idr)
	write(2, 3000, idr) // the same frame: not a second key frame
	write(3, 6000, idr)

	left := counts.keyFrames.left
	require.Len(t, left, 2)
	assert.Equal(t, keyFrameLeft{ts: 3000, at: now, sinceUnanswered: 400 * time.Millisecond, sinceAsked: 100 * time.Millisecond}, left[0])
	assert.Equal(t, keyFrameLeft{ts: 6000, at: now, sinceUnanswered: -1, sinceAsked: -1}, left[1])
}

func TestStartsKeyFrame(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		mime    string
		payload []byte
		want    bool
	}{
		{"H.264 IDR", "video/H264", []byte{0x65, 0}, true},
		{"H.264 P", "video/H264", []byte{0x41, 0}, false},
		{"H.264 STAP-A with SPS, PPS, IDR", "video/H264", []byte{24, 0, 1, 0x67, 0, 1, 0x68, 0, 2, 0x65, 0}, true},
		{"H.264 STAP-A with SPS alone", "video/H264", []byte{24, 0, 1, 0x67}, false},
		{"H.264 FU-A start of IDR", "video/H264", []byte{28, 0x80 | 5, 0}, true},
		{"H.264 FU-A middle of IDR", "video/H264", []byte{28, 5, 0}, false},
		{"H.265 CRA", "video/H265", []byte{21 << 1, 1, 0}, true},
		{"H.265 TRAIL_R", "video/H265", []byte{1 << 1, 1, 0}, false},
		{"H.265 AP with VPS, IDR", "video/H265", []byte{48 << 1, 1, 0, 2, 32 << 1, 1, 0, 2, 19 << 1, 1}, true},
		{"H.265 FU start of IDR", "video/H265", []byte{49 << 1, 1, 0x80 | 19, 0}, true},
		{"H.265 FU end of IDR", "video/H265", []byte{49 << 1, 1, 0x40 | 19, 0}, false},
		{"H.265 AP with a broken size", "video/H265", []byte{48 << 1, 1, 0, 9, 19 << 1, 1}, false},
		{"empty", "video/H265", nil, false},
		{"AV1 first packet of a sequence", "video/AV1", []byte{0x18, 0x0a}, true},
		{"AV1 inter frame", "video/AV1", []byte{0x10, 0x32}, false},
		{"AV1 empty", "video/AV1", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, c.want, startsKeyFrame(c.mime, c.payload))
		})
	}
}

// A resend held back gets no FlexFEC: the resends interceptor is between the NACK responder and
// FlexFEC, as newAPI puts them.
func TestResendsHeldBackGetNoFlexFEC(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	counts := &resends{}
	fec, err := flexfec.NewFecInterceptor(flexfec.NumMediaPackets(10), flexfec.NumFECPackets(1))
	require.NoError(t, err)

	fecInterceptor, err := fec.NewInterceptor("")
	require.NoError(t, err)

	// The first is the nearest to the network, as the registry builds it.
	chain := interceptor.NewChain([]interceptor.Interceptor{
		&othersInterceptor{counts: counts},
		fecInterceptor,
		&resendsInterceptor{counts: counts, now: func() time.Time { return now }},
	})

	var fecSent int

	sink := interceptor.RTPWriterFunc(func(h *rtp.Header, _ []byte, _ interceptor.Attributes) (int, error) {
		if h.SSRC == 2 {
			fecSent++
		}

		return 0, nil
	})
	video := chain.BindLocalStream(&interceptor.StreamInfo{
		SSRC: 1, MimeType: "video/H265", SSRCForwardErrorCorrection: 2, PayloadTypeForwardErrorCorrection: 49,
	}, sink)
	write := func(seq uint16) {
		_, err := video.Write(&rtp.Header{SSRC: 1, PayloadType: 96, SequenceNumber: seq}, make([]byte, 100), nil)
		require.NoError(t, err)
	}

	for seq := range uint16(100) {
		write(seq)
	}

	require.Equal(t, 10, fecSent, "one FlexFEC packet for ten of the video")

	// A second later, the browser asks the first 50 again: too late, held back, and no FlexFEC.
	now = now.Add(time.Second)

	for seq := range uint16(50) {
		write(seq)
	}

	assert.Equal(t, 10, fecSent)

	c := counts.second()
	assert.Equal(t, int64(50), c.held)
	assert.Equal(t, int64(10), c.other)
}

// The last key frame's packets go again at any age, within the share; an older frame's do not.
func TestResendsMendTheLastKeyFrameAtAnyAge(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	counts := &resends{}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)

	idr := []byte{19 << 1, 1, 0}  // IDR_W_RADL
	trail := []byte{1 << 1, 1, 0} // TRAIL_R
	write := func(seq uint16, ts uint32, payload []byte) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: ts}, payload, nil)
		require.NoError(t, err)
	}

	write(0, 0, trail)
	write(1, 3000, idr)
	write(2, 3000, trail) // the key frame's next packet
	write(3, 6000, trail)

	now = now.Add(1500 * time.Millisecond) // a round trip of 1.5 s

	write(1, 3000, idr)
	write(2, 3000, trail)
	write(3, 6000, trail) // not the key frame's: too late
	write(0, 0, trail)

	c := counts.second()
	assert.Equal(t, []int64{2, 2}, []int64{c.resent, c.held})
}

// A packet sent after the last key frame that the station cannot resend, and the browser asks
// again, asks the encoder for a key frame at once, not when the browser's own wait of 3 s runs out. The first ask of a
// packet held back is no loss yet: one that came out of order is asked once and comes
// (a key frame each 3 s on a path with no loss). No more than one in ownKeyFrameGap,
// the browser's own pace, so a choke gets no more key frames than the browser would ask (an earlier limit of
// one a second kept the choke). A packet older than the last key frame needs none: the browser
// starts from it.
func TestResendsAskAKeyFrameForALossTheyCannotMend(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	asked := 0
	counts := &resends{mend: func() { asked++ }}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)

	idr := []byte{19 << 1, 1, 0}  // IDR_W_RADL
	trail := []byte{1 << 1, 1, 0} // TRAIL_R
	write := func(seq uint16, ts uint32, payload []byte) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: ts}, payload, nil)
		require.NoError(t, err)
	}

	write(0, 0, trail)

	now = now.Add(33 * time.Millisecond)

	write(1, 3000, idr)
	write(2, 6000, trail)

	now = now.Add(600 * time.Millisecond)

	write(0, 0, trail) // before the key frame: held, no key frame asked
	assert.Equal(t, 0, asked)

	write(0, 0, trail) // asked again: still older than the key frame
	assert.Equal(t, 0, asked)

	write(2, 6000, trail) // after it, held: it may have come out of order
	assert.Equal(t, 0, asked)

	write(2, 6000, trail) // asked again: lost, a key frame asked
	assert.Equal(t, 1, asked)

	write(3, 9000, trail)

	now = now.Add(600 * time.Millisecond)

	write(3, 9000, trail)
	write(3, 9000, trail) // lost too, within the gap: none
	assert.Equal(t, 1, asked)

	now = now.Add(ownKeyFrameGap)

	// Gone from the responder's buffer: asked by a NACK, a key frame asked again after the gap.
	for seq := uint16(4); seq < 4+responderPackets; seq++ {
		write(seq, 12000+uint32(seq), trail)
	}

	raw, err := rtcp.Marshal([]rtcp.Packet{&rtcp.TransportLayerNack{MediaSSRC: 1, Nacks: []rtcp.NackPair{{PacketID: 3}}}})
	require.NoError(t, err)

	reader := r.BindRTCPReader(interceptor.RTCPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
		return copy(b, raw), a, nil
	}))
	_, _, err = reader.Read(make([]byte, 1500), nil)
	require.NoError(t, err)
	assert.Equal(t, 2, asked)
}

// After a key frame that went whole, the next loss asks one again within ownKeyFrameGapClear: short
// drops of a path with room come each 3-4 s, and at the gap of a choke the picture waited 3-4 s
// for each. A key frame of which a resend was
// held back did not go whole: the path is choked, and the next waits ownKeyFrameGap.
func TestResendsAskTheNextKeyFrameSoonerWhenTheLastWentWhole(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	asked := 0
	counts := &resends{mend: func() { asked++ }}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)

	idr := []byte{19 << 1, 1, 0}  // IDR_W_RADL
	trail := []byte{1 << 1, 1, 0} // TRAIL_R
	write := func(seq uint16, ts uint32, payload []byte) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: ts}, payload, nil)
		require.NoError(t, err)
	}
	lose := func(seq uint16, ts uint32) { // asked twice after its resend was held: lost
		write(seq, ts, trail)
		write(seq, ts, trail)
	}

	write(1, 3000, idr)

	now = now.Add(33 * time.Millisecond)

	write(2, 6000, trail)

	now = now.Add(600 * time.Millisecond)

	lose(2, 6000)
	require.Equal(t, 1, asked)

	// The key frame it asked for goes whole; a drop 1.2 s later is mended at once.
	write(3, 9000, idr)

	now = now.Add(33 * time.Millisecond)

	write(4, 12000, trail)

	now = now.Add(1200 * time.Millisecond)

	lose(4, 12000)
	assert.Equal(t, 2, asked)

	// This key frame's resend is held back (late): the path is choked, the next waits the long gap.
	write(5, 15000, idr)

	now = now.Add(33 * time.Millisecond)

	write(6, 18000, trail)

	now = now.Add(600 * time.Millisecond)

	big := append(append([]byte{}, idr...), make([]byte, 1200)...)
	for range 200 { // the key frame's resends, over the share's floor of a second with little video
		write(5, 15000, big)
	}

	now = now.Add(600 * time.Millisecond)

	lose(6, 18000)
	assert.Equal(t, 2, asked)

	now = now.Add(ownKeyFrameGap)

	write(7, 21000, trail)

	now = now.Add(600 * time.Millisecond)

	lose(7, 21000)
	assert.Equal(t, 3, asked)
}

// A packet the station never had — lost on its way from the encoder, a number skipped — is no less
// lost than one it could not resend: after the last key frame's start it asks one at once. Asked
// only as gone, the picture stood 3 s for the browser's own ask (wifi-good at
// 60 fps: one packet, asked 26 times, nack_missed 26, no key frame of the station's own).
func TestResendsAskAKeyFrameForAPacketTheyNeverHad(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	asked := 0
	counts := &resends{mend: func() { asked++ }}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)

	idr := []byte{19 << 1, 1, 0}  // IDR_W_RADL
	trail := []byte{1 << 1, 1, 0} // TRAIL_R
	write := func(seq uint16, ts uint32, payload []byte) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: ts}, payload, nil)
		require.NoError(t, err)
	}
	nack := func(seq uint16) {
		raw, err := rtcp.Marshal([]rtcp.Packet{&rtcp.TransportLayerNack{MediaSSRC: 1, Nacks: []rtcp.NackPair{{PacketID: seq}}}})
		require.NoError(t, err)

		reader := r.BindRTCPReader(interceptor.RTCPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
			return copy(b, raw), a, nil
		}))
		_, _, err = reader.Read(make([]byte, 1500), nil)
		require.NoError(t, err)
	}

	write(10, 0, trail)
	write(12, 0, trail) // 11 never came: before the key frame, it matters no more
	write(13, 3000, idr)
	write(14, 3000, idr)
	write(16, 6000, trail) // 15 never came

	nack(11)
	assert.Equal(t, 0, asked, "a number skipped before the last key frame")

	nack(15)
	assert.Equal(t, 1, asked, "a number skipped after it: a key frame at once")
}

// A drop's packets, asked together as the path comes back, are a loss at the first ask: dropHeld
// resends held back one after another. Held back alone, a packet may have come out of order.
func TestResendsTakeADropAsALossAtTheFirstAsk(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	asked := 0
	counts := &resends{mend: func() { asked++ }}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)

	idr := []byte{19 << 1, 1, 0}  // IDR_W_RADL
	trail := []byte{1 << 1, 1, 0} // TRAIL_R
	write := func(seq uint16, ts uint32, payload []byte) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: ts}, payload, nil)
		require.NoError(t, err)
	}

	write(0, 0, idr)

	for seq := uint16(1); seq <= 2*dropHeld; seq++ {
		write(seq, 3000*uint32(seq), trail)
	}

	now = now.Add(600 * time.Millisecond)

	write(1, 3000, trail) // late, held back alone: it may have come out of order
	assert.Equal(t, 0, asked)

	now = now.Add(2 * dropWindow)

	for seq := uint16(2); seq < 1+dropHeld; seq++ {
		write(seq, 3000*uint32(seq), trail)
	}

	assert.Equal(t, 0, asked, "one short of a drop")

	write(1+dropHeld, 3000*uint32(1+dropHeld), trail)
	assert.Equal(t, 1, asked, "a drop: lost at the first ask")
}

// After a loss the browser waits for a key frame: what was sent before it goes no more, however
// young and within the share; what came after it does.
func TestResendsSendNothingSentBeforeALoss(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	counts := &resends{mend: func() {}}
	r := &resendsInterceptor{counts: counts, now: func() time.Time { return now }}
	sink := interceptor.RTPWriterFunc(func(*rtp.Header, []byte, interceptor.Attributes) (int, error) { return 0, nil })
	video := r.BindLocalStream(&interceptor.StreamInfo{SSRC: 1, MimeType: "video/H265"}, sink)

	idr := []byte{19 << 1, 1, 0}  // IDR_W_RADL
	trail := []byte{1 << 1, 1, 0} // TRAIL_R
	write := func(seq uint16, ts uint32, payload []byte) {
		_, err := video.Write(&rtp.Header{SSRC: 1, SequenceNumber: seq, Timestamp: ts}, payload, nil)
		require.NoError(t, err)
	}

	write(0, 0, idr)
	write(1, 3000, trail)

	now = now.Add(600 * time.Millisecond)

	write(2, 6000, trail)
	write(1, 3000, trail)
	write(1, 3000, trail) // late and asked again: lost
	require.Equal(t, int64(2), counts.held.Load())

	now = now.Add(10 * time.Millisecond)

	write(3, 9000, trail)

	now = now.Add(10 * time.Millisecond)

	write(2, 6000, trail) // young, sent before the loss: held
	assert.Equal(t, int64(3), counts.held.Load())

	write(3, 9000, trail) // after it: goes
	assert.Equal(t, int64(3), counts.held.Load())
}
