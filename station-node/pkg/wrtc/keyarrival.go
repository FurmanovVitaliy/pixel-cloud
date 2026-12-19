package wrtc

import (
	"sync"
	"time"
)

// keyArrival follows what the browser lacks since the last key frame, by its transport-wide
// feedback on each send of a packet: the key frame itself, or a packet after it lost for good.
//
// A key frame sent into a path that fell or stopped is lost with the rest, and the browser's next
// ask may be lost too: the station then heard nothing for 3 s on a path already back, the picture
// standing (bench 2026-12-19, 4g-stall-storm: the path back, two asks gone with the stop, the key
// frame 3.0 s later, three stops of eight). The feedback tells both at once — the path carries
// packets, the key frame is not among them — so the next key frame leaves as soon as the path is
// clear (resends.pathClear).
type keyArrival struct {
	mu   sync.Mutex
	ssrc uint32
	ts   uint32 // the RTP timestamp of the key frame followed
	on   bool
	// packets holds the sequence numbers of the key frame's packets, missing those no feedback told
	// received.
	packets map[uint16]struct{}
	missing map[uint16]struct{}
	// lost holds the packets no resend mended: asked again after one was held back, or gone from
	// the responder's buffer. A resend that goes after all, or one still in the path's queue when
	// the browser asked again, mends it: a key frame made for such a loss came with the picture
	// playing (bench 2026-12-19, four of twenty-eight).
	lost map[uint16]struct{}
	// sentAs is the sequence number each transport-wide number was given to, ours that it was a
	// packet of the stream followed: FlexFEC's have theirs too.
	sentAs [1 << 16]uint16
	ours   [1 << 16]bool
}

// keyBrokenShare is the share of a key frame's packets missing that tells it did not come: FlexFEC
// mends the browser less than this without a word to the station, and fewer missing are the
// resends' to mend.
const keyBrokenShare = 0.2

// started takes the key frame to follow, as its first packet leaves: the browser starts from it,
// whatever was lost before.
func (k *keyArrival) started(ssrc, ts uint32) {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.ssrc, k.ts, k.on = ssrc, ts, true
	k.packets, k.missing, k.lost = map[uint16]struct{}{}, map[uint16]struct{}{}, map[uint16]struct{}{}
}

// sent takes each packet as it leaves, with its transport-wide number: a resend has one of its own.
func (k *keyArrival) sent(transport uint16, ssrc, ts uint32, seq uint16) {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.ours[transport] = k.on && ssrc == k.ssrc
	if !k.ours[transport] {
		return
	}

	k.sentAs[transport] = seq

	if _, again := k.packets[seq]; !again && ts == k.ts {
		k.packets[seq], k.missing[seq] = struct{}{}, struct{}{}
	}
}

// gone takes a packet no resend mended.
func (k *keyArrival) gone(seq uint16) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.on {
		k.lost[seq] = struct{}{}
	}
}

// resent takes a resend that goes.
func (k *keyArrival) resent(seq uint16) {
	k.mu.Lock()
	defer k.mu.Unlock()

	delete(k.lost, seq)
}

// told takes the browser's feedback.
func (k *keyArrival) told(packets []fedBack) {
	k.mu.Lock()
	defer k.mu.Unlock()

	for _, p := range packets {
		if p.received && k.ours[p.seq] {
			delete(k.missing, k.sentAs[p.seq])
			delete(k.lost, k.sentAs[p.seq])
		}
	}
}

// broken tells whether the picture stands until the next key frame: so much of the last one is
// missing that the browser cannot show it, or a packet after it is lost for good.
func (k *keyArrival) broken() bool {
	k.mu.Lock()
	defer k.mu.Unlock()

	return len(k.lost) > 0 ||
		(len(k.missing) > 0 && float64(len(k.missing)) >= keyBrokenShare*float64(len(k.packets)))
}

// pathClear tells whether the packets sent last came through a path with no queue of ours: of
// those sent in the last clearWindow before the newest told of, clearPackets at least came, under
// brakeLossShare of them were lost, and the newest received waited no longer than clearQueue. The
// newest is fresh: feedback of a path that stopped tells of old packets only.
func (b *brake) pathClear(now time.Time) bool {
	queue, ok := b.queueNow()
	if !ok || queue > clearQueue {
		return false
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	var newest int64
	for _, r := range b.reports {
		newest = max(newest, r.sent)
	}

	if now.UnixNano()-newest > int64(clearFresh) {
		return false
	}

	got, lost := 0, 0

	for _, r := range b.reports {
		switch {
		case r.sent < newest-int64(clearWindow):
		case r.received:
			got++
		default:
			lost++
		}
	}

	return got >= clearPackets && float64(lost) < brakeLossShare*float64(got+lost)
}

const (
	clearWindow  = 150 * time.Millisecond
	clearPackets = 8
	// clearQueue is the queue the station's ceiling takes for a standing one too
	// (video_control.go brakeQueueStand): over it a key frame would only deepen it.
	clearQueue = 40 * time.Millisecond
	clearFresh = time.Second
)
