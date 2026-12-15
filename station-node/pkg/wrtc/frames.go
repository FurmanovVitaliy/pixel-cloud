package wrtc

import (
	"log/slog"
	"slices"
	"sync"
	"time"
)

// lateShare: a frame whose first packet leaves this many usual intervals after the last frame's
// is late, as in video-encoder.py.
const lateShare = 1.5

// frameClock follows the video's frames as they leave the station, by RTP timestamp: when the
// first and the last packet of each went, so a frame the browser saw late meets the station's
// and the encoder's lines of it. It sees what the resends interceptor sees: first
// sends only, the resends are counted there.
type frameClock struct {
	mu sync.Mutex

	ts            uint32
	first, last   time.Time
	packets       int
	open          bool
	lastFirst     time.Time
	usual         time.Duration
	gaps, spreads []time.Duration
	late          []lateFrame
}

// lateFrame is a frame that left late: its RTP timestamp, its first packet's wall-clock time,
// how long after the last frame and how long its packets took to leave.
type lateFrame struct {
	ts      uint32
	at      time.Time
	gap     time.Duration
	spread  time.Duration
	packets int
}

// packet takes a first send of a packet of the video.
func (f *frameClock) packet(ts uint32, marker bool, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.open && ts != f.ts {
		f.end() // the last frame had no marker: a lost one, or a payloader without it
	}

	if !f.open {
		f.ts, f.first, f.packets, f.open = ts, now, 0, true
	}

	f.last = now
	f.packets++

	if marker {
		f.end()
	}
}

func (f *frameClock) end() {
	f.open = false
	spread := f.last.Sub(f.first)
	f.spreads = append(f.spreads, spread)

	if !f.lastFirst.IsZero() {
		gap := f.first.Sub(f.lastFirst)
		f.gaps = append(f.gaps, gap)

		if f.usual > 0 && float64(gap) > float64(f.usual)*lateShare {
			f.late = append(f.late, lateFrame{ts: f.ts, at: f.first, gap: gap, spread: spread, packets: f.packets})
		}
	}

	f.lastFirst = f.first
}

// framesSecond is a second of frames leaving.
type framesSecond struct {
	frames      int
	gap, spread []time.Duration // median, 95th percentile, most
	late        []lateFrame
}

// second takes the second gone; its median interval is what the next one calls usual.
func (f *frameClock) second() framesSecond {
	f.mu.Lock()
	defer f.mu.Unlock()

	s := framesSecond{frames: len(f.spreads), gap: quantiles(f.gaps), spread: quantiles(f.spreads), late: f.late}
	if len(s.gap) > 0 {
		f.usual = s.gap[0]
	}

	f.gaps, f.spreads, f.late = nil, nil, nil

	return s
}

func quantiles(values []time.Duration) []time.Duration {
	if len(values) == 0 {
		return nil
	}

	sorted := slices.Clone(values)
	slices.Sort(sorted)

	at := func(share float64) time.Duration { return sorted[min(len(sorted)-1, int(share*float64(len(sorted))))] }

	return []time.Duration{at(0.5), at(0.95), sorted[len(sorted)-1]}
}

func msOf(values []time.Duration) []float64 {
	out := make([]float64, len(values))
	for i, v := range values {
		out[i] = float64(v.Microseconds()/100) / 10
	}

	return out
}

// log writes the second and its late frames.
func (s framesSecond) log(log *slog.Logger) {
	if s.frames == 0 {
		return
	}

	log.Info("the station's frames",
		slog.Int("frames", s.frames),
		slog.Any("gap_ms", msOf(s.gap)),
		slog.Any("spread_ms", msOf(s.spread)))

	for _, l := range s.late {
		log.Info("the station's frame late",
			slog.Uint64("rtp", uint64(l.ts)),
			slog.Int64("t", l.at.UnixMilli()),
			slog.Any("gap_ms", msOf([]time.Duration{l.gap})[0]),
			slog.Any("spread_ms", msOf([]time.Duration{l.spread})[0]),
			slog.Int("packets", l.packets))
	}
}
