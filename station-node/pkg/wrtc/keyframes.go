package wrtc

import (
	"encoding/binary"
	"log/slog"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

// keyFrameWait follows how long the browser waits for a key frame: from the first
// packet the station could not resend, and from the first key frame asked, to the next key frame
// that leaves. A lost packet the station cannot resend leaves the browser's picture standing
// until a key frame.
type keyFrameWait struct {
	mu                    sync.Mutex
	unansweredAt, askedAt time.Time
	left                  []keyFrameLeft
}

// keyFrameLeft is a key frame as it left: its RTP timestamp, wall-clock time and how long it
// came after the first unanswered packet and the first ask, -1 when there were none.
type keyFrameLeft struct {
	ts                          uint32
	at                          time.Time
	sinceUnanswered, sinceAsked time.Duration
}

// unanswered takes a packet asked again that did not go.
func (k *keyFrameWait) unanswered(now time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.unansweredAt.IsZero() {
		k.unansweredAt = now
	}
}

// asked takes a PLI or FIR.
func (k *keyFrameWait) asked(now time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.askedAt.IsZero() {
		k.askedAt = now
	}
}

// sent takes a key frame's first packet: what it waited for is over.
func (k *keyFrameWait) sent(ts uint32, now time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()

	since := func(t time.Time) time.Duration {
		if t.IsZero() {
			return -1
		}

		return now.Sub(t)
	}

	k.left = append(k.left, keyFrameLeft{ts: ts, at: now, sinceUnanswered: since(k.unansweredAt), sinceAsked: since(k.askedAt)})
	k.unansweredAt, k.askedAt = time.Time{}, time.Time{}
}

// log writes the key frames that left since the last call; -1 is a wait that was not.
func (k *keyFrameWait) log(log *slog.Logger) {
	k.mu.Lock()
	left := k.left
	k.left = nil
	k.mu.Unlock()

	ms := func(d time.Duration) int64 {
		if d < 0 {
			return -1
		}

		return d.Milliseconds()
	}

	for _, f := range left {
		log.Info("the station's key frame",
			slog.Uint64("rtp", uint64(f.ts)),
			slog.Int64("t", f.at.UnixMilli()),
			slog.Int64("since_unanswered_ms", ms(f.sinceUnanswered)),
			slog.Int64("since_asked_ms", ms(f.sinceAsked)))
	}
}

// startsKeyFrame tells whether an RTP payload carries a key frame's picture (H.264 IDR, H.265
// IRAP): whole, in an aggregation packet, or as the first fragment; for AV1 the first packet of a
// new coded video sequence.
func startsKeyFrame(mime string, payload []byte) bool {
	switch mime {
	case webrtc.MimeTypeH265:
		return h265Key(payload)
	case webrtc.MimeTypeAV1:
		return av1Key(payload)
	default:
		return h264Key(payload)
	}
}

// av1Key reads the N bit of the AV1 aggregation header (RTP payload format for AV1, 4.4): the
// packet is the first of a new coded video sequence, which starts with a key frame.
func av1Key(p []byte) bool {
	return len(p) > 0 && p[0]&0x08 != 0
}

func h264Key(p []byte) bool {
	if len(p) < 2 {
		return false
	}

	isIDR := func(t byte) bool { return t == 5 }

	switch t := p[0] & 0x1f; t {
	case 24: // STAP-A
		return anyAggregated(p[1:], func(nal []byte) bool { return isIDR(nal[0] & 0x1f) })
	case 28: // FU-A
		return p[1]&0x80 != 0 && isIDR(p[1]&0x1f)
	default:
		return isIDR(t)
	}
}

func h265Key(p []byte) bool {
	if len(p) < 3 {
		return false
	}

	isIRAP := func(t byte) bool { return t >= 16 && t <= 21 }

	switch t := p[0] >> 1 & 0x3f; t {
	case 48: // AP
		return anyAggregated(p[2:], func(nal []byte) bool { return isIRAP(nal[0] >> 1 & 0x3f) })
	case 49: // FU
		return p[2]&0x80 != 0 && isIRAP(p[2]&0x3f)
	default:
		return isIRAP(t)
	}
}

// anyAggregated walks the NAL units of an aggregation packet: each a 16-bit size and the unit.
func anyAggregated(p []byte, is func(nal []byte) bool) bool {
	for len(p) > 2 {
		size := int(binary.BigEndian.Uint16(p))
		p = p[2:]

		if size == 0 || size > len(p) {
			return false
		}

		if is(p[:size]) {
			return true
		}

		p = p[size:]
	}

	return false
}
