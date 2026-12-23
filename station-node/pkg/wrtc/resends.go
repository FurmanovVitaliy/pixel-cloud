package wrtc

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/nack"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

// resends counts what the station really sends of the video and what the browser asks again:
// whether a choke is the network's alone or the station's resends on top of it (the
// station sent 20-29 Mbit/s while the browser got 5-6 and the bitrate asked was 3). Its
// interceptor sits between the NACK responder and FlexFEC, so it sees the responder's resends
// before FlexFEC does; othersInterceptor, the innermost, counts the FlexFEC it adds.
//
// It also holds the resends back in a choke: a packet older than resendMaxAge would come
// after its frame was due, and resends over resendShare of the stream only deepen the queue that
// lost the packets (7.8 Mbit/s of resends on 0.7 of video, a round trip of 1.7 s).
// A resend held back here gets no FlexFEC either: under it, FlexFEC protected the resends it held,
// 36 % of the video against 10 %.
//
// And it tells why an asked packet did not go: held back here, or gone from the NACK
// responder's buffer before the browser asked (600-6800 packets
// asked a second, none resent, none held); and how long after the first packet it could not
// resend the next key frame left.
//
// A loss it cannot mend asks the encoder for a key frame at once (mend), not when the browser's
// own wait of 3 s without a frame to decode runs out (every freeze after an
// unanswered packet lasted 2.7-3.4 s, the key frame left 10-35 ms after the browser's ask).
type resends struct {
	original, resent, other    atomic.Int64 // packets
	originalB, resentB, otherB atomic.Int64 // bytes
	nackAsked, keyFramesAsked  atomic.Int64
	held, heldB                atomic.Int64 // resends not sent
	nackMissed                 atomic.Int64 // asked packets the responder no longer has
	nackOldest                 atomic.Int64 // the age of the oldest asked packet, ns
	frames                     frameClock
	keyFrames                  keyFrameWait
	// mime: the track's codec once chooseCodec replaced the H.264 one (a string); pion binds the
	// stream once, with the H.264 track it starts with, and does not again.
	mime atomic.Value
	// mend asks the encoder for a key frame, nil for none; set before the stream starts.
	mend   func()
	mendMu sync.Mutex
	// mendedAt is when mend was called last.
	mendedAt time.Time
	// keyLeft is when the last key frame left, with mendMu held; arrival follows what the browser
	// lacks since.
	keyLeft time.Time
	arrival keyArrival
}

// ownKeyFrameGap is the least time between two key frames the station asks itself: the browser's
// own pace of asking (a PLI each 3 s without a frame to decode), so a choke gets no more key
// frames than the browser would ask, only sooner. An earlier limit of one a second kept the choke going.
const ownKeyFrameGap = 3 * time.Second

// ownKeyFrameGapClear is that least time after a key frame of which no resend was held back: it
// went whole, the path has room, and the loss is a short drop of it — they came each 3-4 s, and at
// ownKeyFrameGap the picture waited 3-4 s for each. The encoder
// takes no more than one a second anyway (video_control.go — keyframeInterval).
const ownKeyFrameGapClear = time.Second

// lost takes a packet the station could not resend; one lost after the last key frame's start
// leaves the browser's picture standing until a key frame: one is asked, within ownKeyFrameGap —
// ownKeyFrameGapClear when no resend of the last key frame was held back (keyHeld).
func (r *resends) lost(seq uint16, lost, keyHeld bool, now time.Time) {
	r.keyFrames.unanswered(now)

	if !lost || r.mend == nil {
		return
	}

	r.mendMu.Lock()

	gap := ownKeyFrameGapClear
	if keyHeld {
		gap = ownKeyFrameGap
	}

	ask := r.mendedAt.IsZero() || now.Sub(r.mendedAt) >= gap
	if ask {
		r.mendedAt = now
	}

	r.mendMu.Unlock()
	r.arrival.gone(seq)

	if ask {
		r.mend()
	}
}

// keyStarted takes a key frame as its first packet leaves: the browser starts from it, whatever
// was lost before.
func (r *resends) keyStarted(ssrc, ts uint32, now time.Time) {
	r.keyFrames.sent(ts, now)
	r.arrival.started(ssrc, ts)

	r.mendMu.Lock()
	r.keyLeft = now
	r.mendMu.Unlock()
}

// pathClear takes a path seen clear (brake.pathClear) and asks the key frame the picture stands
// for: the last one did not come, or a packet after it is lost for good and the next was refused
// within the gap. The gap of a choke is over with the choke; ownKeyFrameGapClear from the last one
// is kept. It tells whether it asked.
func (r *resends) pathClear(now time.Time) bool {
	if r.mend == nil {
		return false
	}

	broken := r.arrival.broken()

	r.mendMu.Lock()

	ask := broken && !r.keyLeft.IsZero() && now.Sub(r.keyLeft) >= ownKeyFrameGapClear && now.Sub(r.mendedAt) >= ownKeyFrameGapClear
	if ask {
		r.mendedAt = now
	}
	r.mendMu.Unlock()

	if ask {
		r.mend()
	}

	return ask
}

const (
	resendMaxAge = 500 * time.Millisecond
	resendShare  = 0.3
	// Under this a second's resends always go: a few lost packets on a quiet path.
	resendFloorBytes = 64 << 10
	// The NACK responder's buffer, in packets (registerInterceptors): a key frame's packet asked
	// at a round trip of 2 s is still in it at 12 Mbit/s. A packet this many numbers behind the
	// newest sent is gone from it.
	responderPackets = 4096
)

// registerInterceptors is pion's RegisterDefaultInterceptors with a NACK responder of
// responderPackets; the rest as pion's.
func registerInterceptors(media *webrtc.MediaEngine, interceptors *interceptor.Registry) error {
	generator, err := nack.NewGeneratorInterceptor()
	if err != nil {
		return err
	}

	responder, err := nack.NewResponderInterceptor(nack.ResponderSize(responderPackets))
	if err != nil {
		return err
	}

	media.RegisterFeedback(webrtc.RTCPFeedback{Type: "nack"}, webrtc.RTPCodecTypeVideo)
	media.RegisterFeedback(webrtc.RTCPFeedback{Type: "nack", Parameter: pliParameter}, webrtc.RTPCodecTypeVideo)
	interceptors.Add(responder)
	interceptors.Add(generator)

	if err := webrtc.ConfigureRTCPReports(interceptors); err != nil {
		return err
	}

	if err := webrtc.ConfigureSimulcastExtensionHeaders(media); err != nil {
		return err
	}

	if err := webrtc.ConfigureStatsInterceptor(interceptors); err != nil {
		return err
	}

	return webrtc.ConfigureTWCCSender(media, interceptors)
}

type resendsFactory struct{ counts *resends }

type othersFactory struct{ counts *resends }

func (f othersFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	return &othersInterceptor{counts: f.counts}, nil
}

// othersInterceptor counts the packets of another SSRC on the video stream: FlexFEC, or RTX. It
// is the innermost interceptor, nearest the network, so it sees what FlexFEC adds.
type othersInterceptor struct {
	interceptor.NoOp
	counts *resends
}

func (o *othersInterceptor) BindLocalStream(info *interceptor.StreamInfo, writer interceptor.RTPWriter) interceptor.RTPWriter {
	if !videoMime(info.MimeType) {
		return writer
	}

	return interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		if header.SSRC != info.SSRC {
			o.counts.other.Add(1)
			o.counts.otherB.Add(int64(header.MarshalSize() + len(payload)))
		}

		return writer.Write(header, payload, attributes)
	})
}

func (f resendsFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	return &resendsInterceptor{counts: f.counts, now: time.Now}, nil
}

type resendsInterceptor struct {
	interceptor.NoOp
	counts *resends
	now    func() time.Time

	mu      sync.Mutex
	streams map[uint32]*videoStream // by SSRC
}

// videoStream is what the interceptor keeps of one video stream's first sends.
type videoStream struct {
	mu     sync.Mutex
	sent   [1 << 16]bool
	sentAt [1 << 16]time.Time
	// held: a resend of it was held back before; asked again, it did not come out of order.
	held   [1 << 16]bool
	newest uint16
	// started: newest holds a number sent.
	started bool
	budget  resendBudget
	keyTS   uint32 // the RTP timestamp of the last key frame seen
	keyAt   time.Time
	keySeq  uint16 // the sequence number of its first packet
	keyed   bool
	// keyHeld: a resend of the last key frame was held back — it did not go whole.
	keyHeld bool
	// heldRun counts the resends held back one after another, each within dropWindow of the last
	// (heldRunAt): the browser asks a drop's packets together.
	heldRun   int
	heldRunAt time.Time
	// brokenAt is when the last loss after a key frame was seen: the browser decodes nothing sent
	// before it until the next key frame, so none of that goes again.
	brokenAt time.Time
}

// A drop of the path loses its packets one after another, and the browser asks them together as
// it comes back: dropHeld resends held back within dropWindow of each other are a loss at the first
// ask. A packet that only came out of order is asked alone; waiting for the second ask of a drop's
// packets kept the picture standing a round of the browser's asks longer, 125-140 ms after each
// drop of the path (bench, chaos: 14 drops in 4 minutes, the key frame left 185 ms after the path
// came back).
const (
	dropHeld   = 8
	dropWindow = 20 * time.Millisecond
)

// afterKey tells whether a packet first sent at the given time came with or after the last key frame's start; with
// no key frame seen, every packet does.
func (v *videoStream) afterKey(at time.Time) bool {
	return !v.keyed || !at.Before(v.keyAt)
}

// skippedAfterKey tells whether a number the station never sent lies between the last key frame's
// first packet and the newest: a packet lost on its way from the encoder, which no resend can mend.
func (v *videoStream) skippedAfterKey(seq uint16) bool {
	if !v.keyed {
		return seq-v.newest > 1<<15 // behind the newest
	}

	return seq-v.keySeq <= v.newest-v.keySeq
}

func (r *resendsInterceptor) clock() time.Time {
	if r.now == nil {
		return time.Now()
	}

	return r.now()
}

func (r *resendsInterceptor) stream(ssrc uint32) *videoStream {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.streams[ssrc]
}

// budgetQuarter is the span of the video the budget also follows: a cut of the encoder lowers the
// resends within it, not a second later.
const budgetQuarter = 250 * time.Millisecond

// resendBudget is one stream's resends of the current second against its video of the last, or of
// the last quarter second when that was the less. Against the last second alone, the second after
// the regulator cut the encoder to a path that fell let 30 % of the video before the fall in
// resends: 5.1 Mbit/s of them on 1.3 of video into a path of 3, the freeze a second longer (a test
// fall from 25 to 3 Mbit/s).
type resendBudget struct {
	second           time.Time
	video, lastVideo int64 // bytes
	resent           int64
	quarterAt        time.Time
	// quarter, lastQuarter: the video of this quarter second and of the one before, bytes.
	quarter, lastQuarter int64
}

// turn starts a new second, and a new quarter, when the last one is over.
func (b *resendBudget) turn(now time.Time) {
	if now.Sub(b.second) >= time.Second {
		b.second, b.lastVideo, b.video, b.resent = now, b.video, 0, 0
	}

	if gone := now.Sub(b.quarterAt); gone >= budgetQuarter {
		b.lastQuarter = b.quarter
		// A quarter went by with no video at all.
		if gone >= 2*budgetQuarter {
			b.lastQuarter = 0
		}

		b.quarter, b.quarterAt = 0, now
	}
}

// add counts a packet of video sent for the first time.
func (b *resendBudget) add(now time.Time, size int64) {
	b.turn(now)
	b.video += size
	b.quarter += size
}

// allows tells whether a resend of size bytes still fits in this second, and counts it if so.
func (b *resendBudget) allows(now time.Time, size int64) bool {
	b.turn(now)

	video := min(b.lastVideo, b.lastQuarter*int64(time.Second/budgetQuarter))

	limit := max(int64(float64(video)*resendShare), resendFloorBytes)
	if b.resent+size > limit {
		return false
	}

	b.resent += size

	return true
}

// BindLocalStream counts the video stream's packets: a sequence number sent before is a resend.
// Packets of another SSRC pass: othersInterceptor counts them.
func (r *resendsInterceptor) BindLocalStream(info *interceptor.StreamInfo, writer interceptor.RTPWriter) interceptor.RTPWriter {
	if !videoMime(info.MimeType) {
		return writer
	}

	v := &videoStream{}

	r.mu.Lock()
	if r.streams == nil {
		r.streams = map[uint32]*videoStream{}
	}

	r.streams[info.SSRC] = v
	r.mu.Unlock()

	return interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		size := int64(header.MarshalSize() + len(payload))

		if header.SSRC == info.SSRC {
			now := r.clock()

			mime := info.MimeType
			if m, ok := r.counts.mime.Load().(string); ok {
				mime = m
			}

			again, hold, key, lost, keyHeld := v.write(header, payload, mime, size, now)

			switch {
			case hold:
				r.counts.held.Add(1)
				r.counts.heldB.Add(size)
				r.counts.lost(header.SequenceNumber, lost, keyHeld, now)

				return int(size), nil
			case again:
				r.counts.arrival.resent(header.SequenceNumber)
				r.counts.resent.Add(1)
				r.counts.resentB.Add(size)
			default:
				r.counts.original.Add(1)
				r.counts.originalB.Add(size)
				r.counts.frames.packet(header.Timestamp, header.Marker, now)

				if key {
					r.counts.keyStarted(header.SSRC, header.Timestamp, now)
				}
			}
		}

		return writer.Write(header, payload, attributes)
	})
}

// write takes a packet as it goes: whether it was sent before, is to be held back, or starts a
// key frame; and, held back, whether it is lost: sent with or after the last key frame, and held
// back once before — a packet that only came out of order is asked once, and comes; and whether a
// resend of the last key frame was held back.
func (v *videoStream) write(header *rtp.Header, payload []byte, mime string, size int64, now time.Time) (again, hold, key, lost, keyHeld bool) {
	v.mu.Lock()
	defer v.mu.Unlock()

	seq := header.SequenceNumber
	ahead := v.ahead(seq)

	if v.sent[seq] && !ahead {
		hold, lost := v.resend(header.Timestamp, seq, size, now)

		return true, hold, false, lost, v.keyHeld
	}

	v.sent[seq] = true
	v.sentAt[seq] = now
	v.held[seq] = false
	// Half the sequence space ahead is forgotten: it comes round again as a new packet.
	v.sent[seq+1<<15] = false

	v.budget.add(now, size)

	if (!v.keyed || header.Timestamp != v.keyTS) && startsKeyFrame(mime, payload) {
		v.keyTS, v.keyAt, v.keySeq, v.keyed, v.keyHeld = header.Timestamp, now, seq, true, false

		return false, false, true, false, false
	}

	return false, false, false, false, v.keyHeld
}

// resend takes a packet sent before: whether it is held back and, held back, whether it is lost.
func (v *videoStream) resend(ts uint32, seq uint16, size int64, now time.Time) (hold, lost bool) {
	// The last key frame's packets go at any age, within the share: until it comes whole the
	// browser shows nothing, and at a round trip over resendMaxAge none came whole — the
	// picture stayed black with the sound on (56 key frames asked in 20 s).
	ofKey := v.keyed && ts == v.keyTS
	late := now.Sub(v.sentAt[seq]) > resendMaxAge && !ofKey
	// Sent before a loss the browser waits for a key frame after: it decodes none of it, and
	// its resends only take the path from the key frame.
	stale := !ofKey && !v.brokenAt.IsZero() && !v.sentAt[seq].After(v.brokenAt)

	if !stale && !late && v.budget.allows(now, size) {
		return false, false
	}

	return true, v.holdBack(seq, ofKey, now)
}

// holdBack marks a resend held back and tells whether its packet is lost: sent with or after the
// last key frame, and held back once before or one of a drop's packets asked together.
func (v *videoStream) holdBack(seq uint16, ofKey bool, now time.Time) bool {
	if now.Sub(v.heldRunAt) > dropWindow {
		v.heldRun = 0
	}

	v.heldRun++
	v.heldRunAt = now

	lost := (v.held[seq] || v.heldRun >= dropHeld) && v.afterKey(v.sentAt[seq])
	v.held[seq] = true
	v.keyHeld = v.keyHeld || ofKey

	if lost {
		v.brokenAt = now
	}

	return lost
}

// ahead tells whether a number is ahead of the newest sent: a first send, whatever the last round
// left of it. A number skipped on the way from the encoder cleared no mark half the space ahead, and
// the packet that came round to it was held back as a late resend — its frame lost, the picture
// stood 3 s for the browser's key frame. The numbers skipped are not sent in
// this round. It moves the newest to an ahead number, and to the first number of all.
func (v *videoStream) ahead(seq uint16) bool {
	if !v.started {
		v.newest, v.started = seq, true

		return false
	}

	if seq == v.newest || seq-v.newest >= 1<<15 {
		return false
	}

	for s := v.newest + 1; s != seq; s++ {
		v.sent[s], v.sent[s+1<<15] = false, false
	}

	v.newest = seq

	return true
}

// UnbindLocalStream forgets the stream.
func (r *resendsInterceptor) UnbindLocalStream(info *interceptor.StreamInfo) {
	r.mu.Lock()
	delete(r.streams, info.SSRC)
	r.mu.Unlock()
}

// asked takes a packet the browser asks again: gone from the responder's buffer or never sent is
// missed, and the oldest asked is kept.
func (r *resendsInterceptor) asked(ssrc uint32, seq uint16, now time.Time) {
	v := r.stream(ssrc)
	if v == nil {
		return
	}

	v.mu.Lock()
	sent, at, behind := v.sent[seq], v.sentAt[seq], v.newest-seq
	// A number never sent after the last key frame's start is lost on the way from the encoder: as
	// lost as one gone from the buffer.
	afterKey := (sent && v.afterKey(at)) || (!sent && behind < responderPackets && v.skippedAfterKey(seq))
	keyHeld := v.keyHeld
	v.mu.Unlock()

	if !sent || behind >= responderPackets {
		r.counts.nackMissed.Add(1)
		r.counts.lost(seq, afterKey, keyHeld, now)
	}

	if sent {
		age := int64(now.Sub(at))

		for {
			oldest := r.counts.nackOldest.Load()
			if age <= oldest || r.counts.nackOldest.CompareAndSwap(oldest, age) {
				break
			}
		}
	}
}

// BindRTCPReader counts what the browser asks: packets to resend and key frames.
func (r *resendsInterceptor) BindRTCPReader(reader interceptor.RTCPReader) interceptor.RTCPReader {
	return interceptor.RTCPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
		n, a, err := reader.Read(b, a)
		if err != nil {
			return n, a, err
		}

		packets, uerr := rtcp.Unmarshal(b[:n])
		if uerr != nil {
			return n, a, err
		}

		for _, packet := range packets {
			switch p := packet.(type) {
			case *rtcp.TransportLayerNack:
				now := r.clock()

				for _, pair := range p.Nacks {
					for _, seq := range pair.PacketList() {
						r.counts.nackAsked.Add(1)
						r.asked(p.MediaSSRC, seq, now)
					}
				}
			case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
				r.counts.keyFramesAsked.Add(1)
				r.counts.keyFrames.asked(r.clock())
			}
		}

		return n, a, err
	})
}

// videoSecond is one second of the counts.
type videoSecond struct {
	original, resent, other    int64 // packets
	originalB, resentB, otherB int64 // bytes
	nackAsked, keyFramesAsked  int64
	held, heldB                int64
	nackMissed                 int64
	nackOldest                 time.Duration
}

// second takes the counts of the second gone and starts the next.
func (r *resends) second() videoSecond {
	return videoSecond{
		original: r.original.Swap(0), resent: r.resent.Swap(0), other: r.other.Swap(0),
		originalB: r.originalB.Swap(0), resentB: r.resentB.Swap(0), otherB: r.otherB.Swap(0),
		nackAsked: r.nackAsked.Swap(0), keyFramesAsked: r.keyFramesAsked.Swap(0),
		held: r.held.Swap(0), heldB: r.heldB.Swap(0),
		nackMissed: r.nackMissed.Swap(0), nackOldest: time.Duration(r.nackOldest.Swap(0)),
	}
}

// logSeconds writes a line a second while the station resends, sends FlexFEC or RTX, or is
// asked for anything, and the second's frames as they left, until done is closed.
func (r *resends) logSeconds(log *slog.Logger, done <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	for {
		select {
		case <-done:
			return
		case <-tick.C:
		}

		r.frames.second().log(log)
		r.keyFrames.log(log)

		c := r.second()
		if c.resent == 0 && c.held == 0 && c.nackAsked == 0 && c.keyFramesAsked == 0 {
			continue
		}

		log.Info("the station's video second",
			slog.Int64("video_kbps", c.originalB*8/1000),
			slog.Int64("resent_kbps", c.resentB*8/1000),
			slog.Int64("other_kbps", c.otherB*8/1000),
			slog.Int64("video_packets", c.original),
			slog.Int64("resent_packets", c.resent),
			slog.Int64("other_packets", c.other),
			slog.Int64("held_kbps", c.heldB*8/1000),
			slog.Int64("held_packets", c.held),
			slog.Int64("nack_asked", c.nackAsked),
			slog.Int64("nack_missed", c.nackMissed),
			slog.Int64("nack_oldest_ms", c.nackOldest.Milliseconds()),
			slog.Int64("key_frames_asked", c.keyFramesAsked))
	}
}

// videoMime tells the video codecs the station sends.
func videoMime(mime string) bool {
	return mime == webrtc.MimeTypeH264 || mime == webrtc.MimeTypeH265 || mime == webrtc.MimeTypeAV1
}
