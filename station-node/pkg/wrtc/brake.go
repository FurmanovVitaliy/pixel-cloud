package wrtc

import (
	"encoding/binary"
	"strconv"
	"sync"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/sdp/v3"
)

// The station's brake: a path that fell under the stream is seen here, by the browser's
// transport-wide feedback (TWCC) every 50-100 ms, before the page's regulator, which hears it a
// second or two late (its stats a second apart, the cut held back a second by its own rest: the
// bench 2026-11-30, cliff 25 -> 3: 1.8-2.1 s over the path, the overshoot 6.5 s of the 12.4 s in
// freezes). The brake only ever lowers the encoder, once a second at most, and the session holds the
// page's requests under it a while (video_control.go brakeHold); the page's regulator goes on as before (ADR-0009).
//
// A fall, not a 4G gap: over the last brakeWindow of packets sent, the queue is deep (the newest
// packet's one-way delay over the least of brakeBaseFor) and the path delivered under brakeShare
// of what was sent, at its own pace. After a gap the held packets come in a burst — delivered
// faster than sent — and the brake keeps off (the gap of 4G 2026-11-28 22:56:22 lost 26 %).
const (
	brakeWindow   = 300 * time.Millisecond
	brakeQueue    = 120 * time.Millisecond
	brakeShare    = 0.7
	brakeTo       = 0.8
	brakeGap      = time.Second
	brakeBaseFor  = 10 * time.Second
	brakeReceived = 10 // packets the path delivered in the window, at least, to tell its pace
	brakeQueued   = 30 * time.Millisecond
	// A fall loses packets past the path's queue, or fills a deep one: a queue of brakeQueue
	// without either drained by itself — a dip of the pace, a jump of the delay (jitter-heavy
	// braked to 0.3-6 Mbit/s eight times in 3 min, bench 2026-11-30).
	brakeLossShare = 0.02
	brakeDeep      = 300 * time.Millisecond
	brakeGotSpan   = 50 * time.Millisecond
)

// brakeMessage tells the page the station's brake: {"type":"brake","kbps":N}.
func brakeMessage(kbps int) string {
	return `{"type":"brake","kbps":` + strconv.Itoa(kbps) + `}`
}

// sentPacket is a packet the station sent with a transport-wide sequence number.
type sentPacket struct {
	at   int64 // ns, the station's clock; 0 for none
	size int32
}

// report is a packet the browser's feedback told of.
type report struct {
	sent     int64 // ns, the station's clock
	size     int
	received bool
	arrival  int64 // us, the browser's clock
}

// brake follows the packets out and the browser's feedback on them; on calls it with the
// bitrate, in kbit/s, to cut the encoder to. Its methods are safe for concurrent use.
type brake struct {
	on func(kbps int)
	// queue, when set, is told the path's queue on each feedback: the newest packet's one-way delay
	// over the least of brakeBaseFor.
	queue func(time.Duration)
	// keys, when set, follows the last key frame's packets; clear is called on each feedback that
	// shows the path clear.
	keys  *keyArrival
	clear func(now time.Time)

	mu      sync.Mutex
	sent    [1 << 16]sentPacket
	reports []report
	// base holds the least one-way delays (us, the browser's clock less the station's) of the
	// last brakeBaseFor, ascending: the path's own delay, the queue is what is over it.
	base []baseDelay
	last time.Time // the last brake
}

type baseDelay struct {
	at    int64 // ns, the station's clock
	delay int64 // us
}

func newBrake(on func(kbps int)) *brake {
	return &brake{on: on}
}

// packet takes a packet the station sends with its transport-wide sequence number.
func (b *brake) packet(seq uint16, size int, now time.Time) {
	b.mu.Lock()
	b.sent[seq] = sentPacket{at: now.UnixNano(), size: int32(size)} //nolint:gosec // G115: a packet is under the MTU
	b.mu.Unlock()
}

// feedback takes the browser's feedback and brakes when it tells of a fall.
func (b *brake) feedback(fb *rtcp.TransportLayerCC, now time.Time) {
	told := parseFeedback(fb)
	if b.keys != nil {
		b.keys.told(told)
	}

	kbps := b.judge(told, now)
	if kbps > 0 && b.on != nil {
		b.on(kbps)
	}

	if q, ok := b.queueNow(); ok && b.queue != nil {
		b.queue(q)
	}

	if b.clear != nil && b.pathClear(now) {
		b.clear(now)
	}
}

// queueNow is the newest received packet's one-way delay over the path's own, and whether there is one.
func (b *brake) queueNow() (time.Duration, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(b.base) == 0 {
		return 0, false
	}

	var newest *report
	for i := range b.reports {
		if r := &b.reports[i]; r.received && (newest == nil || r.sent > newest.sent) {
			newest = r
		}
	}

	if newest == nil {
		return 0, false
	}

	return time.Duration(newest.arrival-newest.sent/1000-b.base[0].delay) * time.Microsecond, true
}

// judge returns the bitrate to brake to, 0 for none.
//
//nolint:gocyclo // one pass over the feedback; splitting it would change a measured loop
func (b *brake) judge(told []fedBack, now time.Time) int {
	b.mu.Lock()
	defer b.mu.Unlock()

	for _, p := range told {
		sent := b.sent[p.seq]
		// A sequence number of another round of 65536, or of a packet sent before the brake
		// was there: not known.
		if sent.at == 0 || now.UnixNano()-sent.at > int64(brakeBaseFor) {
			continue
		}

		r := report{sent: sent.at, size: int(sent.size), received: p.received, arrival: p.arrival}

		b.reports = append(b.reports, r)
		if r.received {
			b.addBase(sent.at, r.arrival-sent.at/1000)
		}
	}

	if len(b.reports) == 0 {
		return 0
	}

	// The window: the packets sent in the last brakeWindow before the newest one told of.
	newest := b.reports[0].sent
	for _, r := range b.reports {
		newest = max(newest, r.sent)
	}

	from := newest - int64(brakeWindow)

	kept := b.reports[:0]
	for _, r := range b.reports {
		if r.sent >= from-int64(brakeWindow) {
			kept = append(kept, r)
		}
	}

	b.reports = kept

	if now.Sub(b.last) < brakeGap || len(b.base) == 0 {
		return 0
	}

	// What was sent in the window by the station's clock, what came in the last brakeWindow by the
	// browser's: before a fall the path carried the more, and a window of the packets sent mixes the two.
	var sentBytes, gotBytes, got, sentCount, lostCount int

	firstSent, lastSent := newest, int64(0)

	var lastGot, newestGot, newestGotSent int64

	for _, r := range b.reports {
		if r.received {
			lastGot = max(lastGot, r.arrival)
			if r.sent >= newestGotSent {
				newestGot, newestGotSent = r.arrival, r.sent
			}
		}

		if r.sent < from {
			continue
		}

		sentBytes += r.size
		sentCount++

		if !r.received {
			lostCount++
		}

		firstSent, lastSent = min(firstSent, r.sent), max(lastSent, r.sent)
	}
	// The path's pace: what came from the first packet that waited in a queue (brakeQueued over the
	// base) in the last brakeWindow on, all the packets that came then counted. Packets that wait come
	// one after another at the pace of the path's narrowest link; the ones before a fall came at the
	// pace of the room it had, and mixed in they told 7-10 of a path of 3 Mbit/s.
	firstGot := lastGot
	for _, r := range b.reports {
		if r.received && r.arrival > lastGot-brakeWindow.Microseconds() && r.arrival-r.sent/1000-b.base[0].delay >= brakeQueued.Microseconds() {
			firstGot = min(firstGot, r.arrival)
		}
	}

	for _, r := range b.reports {
		if r.received && r.arrival > firstGot {
			got++
			gotBytes += r.size
		}
	}

	sendSpan := time.Duration(lastSent - firstSent)

	gotSpan := time.Duration(lastGot-firstGot) * time.Microsecond
	if got < brakeReceived || sendSpan < brakeWindow/2 || gotSpan < brakeGotSpan {
		return 0
	}

	queue := time.Duration(newestGot-newestGotSent/1000-b.base[0].delay) * time.Microsecond
	sendRate := float64(sentBytes) / sendSpan.Seconds()

	gotRate := float64(gotBytes) / gotSpan.Seconds()
	if queue < brakeQueue || gotRate >= brakeShare*sendRate {
		return 0
	}

	if queue < brakeDeep && float64(lostCount) < brakeLossShare*float64(sentCount) {
		return 0
	}

	b.last = now

	return int(gotRate * 8 / 1000 * brakeTo)
}

// addBase keeps the least delays of the last brakeBaseFor; b.mu held.
func (b *brake) addBase(at, delay int64) {
	for len(b.base) > 0 && b.base[len(b.base)-1].delay >= delay {
		b.base = b.base[:len(b.base)-1]
	}

	b.base = append(b.base, baseDelay{at: at, delay: delay})
	for len(b.base) > 1 && at-b.base[0].at > int64(brakeBaseFor) {
		b.base = b.base[1:]
	}
}

// fedBack is a packet as the feedback tells of it.
type fedBack struct {
	seq      uint16
	received bool
	arrival  int64 // us, the browser's clock
}

// parseFeedback lays the feedback's chunks and deltas out packet by packet.
func parseFeedback(fb *rtcp.TransportLayerCC) []fedBack {
	out := make([]fedBack, 0, fb.PacketStatusCount)

	symbols := make([]uint16, 0, fb.PacketStatusCount)
	for _, chunk := range fb.PacketChunks {
		switch c := chunk.(type) {
		case *rtcp.RunLengthChunk:
			for range c.RunLength {
				symbols = append(symbols, c.PacketStatusSymbol)
			}
		case *rtcp.StatusVectorChunk:
			for _, s := range c.SymbolList {
				// A one-bit symbol is 1 for a packet received, with a small delta.
				if c.SymbolSize == rtcp.TypeTCCSymbolSizeOneBit && s == 1 {
					s = rtcp.TypeTCCPacketReceivedSmallDelta
				}

				symbols = append(symbols, s)
			}
		}
	}

	symbols = symbols[:min(len(symbols), int(fb.PacketStatusCount))]

	arrival := int64(fb.ReferenceTime) * 64_000

	deltas := fb.RecvDeltas
	for i, s := range symbols {
		p := fedBack{seq: fb.BaseSequenceNumber + uint16(i)}

		if s == rtcp.TypeTCCPacketReceivedSmallDelta || s == rtcp.TypeTCCPacketReceivedLargeDelta {
			if len(deltas) == 0 {
				break
			}

			arrival += deltas[0].Delta
			deltas = deltas[1:]
			p.received, p.arrival = true, arrival
		}

		out = append(out, p)
	}

	return out
}

// brakeFactory binds the brake to each connection's streams: it is the nearest interceptor to
// the network, so it sees each packet with the transport-wide sequence number the TWCC header
// interceptor gave it, the resends and FlexFEC's too.
type brakeFactory struct{ brake *brake }

func (f brakeFactory) NewInterceptor(string) (interceptor.Interceptor, error) {
	return &brakeInterceptor{brake: f.brake}, nil
}

type brakeInterceptor struct {
	interceptor.NoOp
	brake *brake
}

func (i *brakeInterceptor) BindLocalStream(info *interceptor.StreamInfo, writer interceptor.RTPWriter) interceptor.RTPWriter {
	var id uint8

	for _, e := range info.RTPHeaderExtensions {
		if e.URI == sdp.TransportCCURI {
			id = uint8(e.ID) //nolint:gosec // G115: an extension ID is 1-255 by RFC 8285
		}
	}

	if id == 0 {
		return writer
	}

	return interceptor.RTPWriterFunc(func(header *rtp.Header, payload []byte, attributes interceptor.Attributes) (int, error) {
		if ext := header.GetExtension(id); len(ext) == 2 {
			seq := binary.BigEndian.Uint16(ext)
			i.brake.packet(seq, header.MarshalSize()+len(payload), time.Now())

			if i.brake.keys != nil {
				i.brake.keys.sent(seq, header.SSRC, header.Timestamp, header.SequenceNumber)
			}
		}

		return writer.Write(header, payload, attributes)
	})
}

func (i *brakeInterceptor) BindRTCPReader(reader interceptor.RTCPReader) interceptor.RTCPReader {
	return interceptor.RTCPReaderFunc(func(b []byte, a interceptor.Attributes) (int, interceptor.Attributes, error) {
		n, attr, err := reader.Read(b, a)
		if err != nil {
			return n, attr, err
		}

		if attr == nil {
			attr = make(interceptor.Attributes)
		}

		packets, perr := attr.GetRTCPPackets(b[:n])
		if perr != nil {
			return n, attr, nil //nolint:nilerr // feedback the brake cannot read is not the reader's error
		}

		for _, p := range packets {
			if fb, ok := p.(*rtcp.TransportLayerCC); ok {
				i.brake.feedback(fb, time.Now())
			}
		}

		return n, attr, nil
	})
}
