package wrtc

import (
	"sync"
	"time"
)

// keyArrival follows whether the last key frame reached the browser, by its transport-wide
// feedback on each send of the frame's packets.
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
	// packets holds the sequence numbers of the frame's packets, missing those no feedback told
	// received, sentAs the transport-wide number of each send of them.
	packets map[uint16]struct{}
	missing map[uint16]struct{}
	sentAs  map[uint16]uint16
}

// keyBrokenShare is the share of a key frame's packets missing that tells it did not come: FlexFEC
// mends the browser less than this without a word to the station, and fewer missing are the
// resends' to mend.
const keyBrokenShare = 0.2

// started takes the key frame to follow, as its first packet leaves.
func (k *keyArrival) started(ssrc, ts uint32) {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.ssrc, k.ts, k.on = ssrc, ts, true
	k.packets, k.missing, k.sentAs = map[uint16]struct{}{}, map[uint16]struct{}{}, map[uint16]uint16{}
}

// sent takes each packet as it leaves, with its transport-wide number: a resend has one of its own.
func (k *keyArrival) sent(transport uint16, ssrc, ts uint32, seq uint16) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if !k.on {
		return
	}

	if ssrc != k.ssrc || ts != k.ts {
		// The transport-wide numbers came round: this one is another packet's now.
		delete(k.sentAs, transport)

		return
	}

	if _, again := k.packets[seq]; !again {
		k.packets[seq], k.missing[seq] = struct{}{}, struct{}{}
	}

	k.sentAs[transport] = seq
}

// told takes the browser's feedback.
func (k *keyArrival) told(packets []fedBack) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if !k.on || len(k.missing) == 0 {
		return
	}

	for _, p := range packets {
		if !p.received {
			continue
		}

		if seq, ok := k.sentAs[p.seq]; ok {
			delete(k.missing, seq)
		}
	}
}

// broken tells whether so much of the last key frame is missing that the browser cannot show it.
func (k *keyArrival) broken() bool {
	k.mu.Lock()
	defer k.mu.Unlock()

	return len(k.missing) > 0 && float64(len(k.missing)) >= keyBrokenShare*float64(len(k.packets))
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
