package wrtc

import (
	"math/rand"
	"testing"
	"time"

	"github.com/pion/interceptor/pkg/twcc"
	"github.com/pion/rtcp"
)

// pathModel delivers packets one by one at its rate, after its delay, holding at most queue of
// them waiting; rate and gaps change by the station's time.
type pathModel struct {
	delay  time.Duration
	queue  time.Duration
	rate   func(at time.Duration) float64 // bit/s
	jitter time.Duration
	free   time.Duration // when the link is free again
	rnd    *rand.Rand
	// inOrder: a packet never overtakes the one before, as netem with a rate (the bench): a packet
	// held by the jitter holds the ones after it, and they come in a bunch.
	inOrder bool
	last    time.Duration
}

// send returns when the packet arrives, false when the queue dropped it.
func (p *pathModel) send(at time.Duration, size int) (time.Duration, bool) {
	start := max(at, p.free)
	if start-at > p.queue {
		return 0, false
	}

	p.free = start + time.Duration(float64(size*8)/p.rate(start)*float64(time.Second))

	arrival := p.free + p.delay
	if p.jitter > 0 {
		arrival += time.Duration(p.rnd.Int63n(int64(p.jitter)))
	}

	if p.inOrder {
		arrival = max(arrival, p.last)
		p.last = arrival
	}

	return arrival, true
}

// stream sends kbps through the path for the time given, a packet of 1200 bytes at a time, the
// browser's feedback every 100 ms of its own; it returns the brakes, with when they came.
func stream(t *testing.T, path *pathModel, kbps func(at time.Duration) int, length time.Duration) []struct {
	at   time.Duration
	kbps int
} {
	t.Helper()

	var brakes []struct {
		at   time.Duration
		kbps int
	}

	zero := time.Unix(1_700_000_000, 0)

	var (
		b   *brake
		now time.Duration
	)

	b = newBrake(func(k int) {
		brakes = append(brakes, struct {
			at   time.Duration
			kbps int
		}{now, k})
	})

	type arrival struct {
		seq uint16
		at  time.Duration
	}

	var pending []arrival

	recorder := twcc.NewRecorder(1)
	nextFeedback := 100 * time.Millisecond

	var seq uint16

	for at := time.Duration(0); at < length; {
		size := 1200
		b.packet(seq, size, zero.Add(at))

		if got, ok := path.send(at, size); ok {
			pending = append(pending, arrival{seq, got})
		}

		seq++
		at += time.Duration(float64(size*8) / float64(kbps(at)*1000) * float64(time.Second))
		// The browser's feedback of what came by now, heard by the station 10 ms later.
		for at >= nextFeedback+10*time.Millisecond {
			kept := pending[:0]
			for _, a := range pending {
				if a.at <= nextFeedback {
					recorder.Record(1, a.seq, a.at.Microseconds())
				} else {
					kept = append(kept, a)
				}
			}

			pending = kept
			now = nextFeedback + 10*time.Millisecond

			for _, p := range recorder.BuildFeedbackPacket() {
				if fb, ok := p.(*rtcp.TransportLayerCC); ok {
					b.feedback(fb, zero.Add(now))
				}
			}

			nextFeedback += 100 * time.Millisecond
		}
	}

	return brakes
}

func TestBrakeCutsAPathThatFellWithinHalfASecond(t *testing.T) {
	t.Parallel()

	// The bench's cliff: 25 Mbit/s, then 3 with a queue of 200 ms; the stream stays at 20.
	path := &pathModel{delay: 15 * time.Millisecond, queue: 200 * time.Millisecond, rate: func(at time.Duration) float64 {
		if at < 2*time.Second {
			return 25e6
		}

		return 3e6
	}}

	brakes := stream(t, path, func(time.Duration) int { return 20_000 }, 3*time.Second)
	if len(brakes) != 1 {
		t.Fatalf("brakes = %v, want one", brakes)
	}

	if brakes[0].at > 2*time.Second+500*time.Millisecond {
		t.Errorf("braked at %v, want within 0.5 s of the fall at 2 s", brakes[0].at)
	}
	// 0.8 of the 3 Mbit/s delivered.
	if brakes[0].kbps < 2000 || brakes[0].kbps > 2700 {
		t.Errorf("braked to %d kbit/s, want ~2400", brakes[0].kbps)
	}
}

func TestBrakeKeepsOffAfterA4GGap(t *testing.T) {
	t.Parallel()

	// 20 Mbit/s, the stream at 10; 250 ms of nothing, then what was held comes in a burst.
	path := &pathModel{delay: 25 * time.Millisecond, queue: 2 * time.Second, rate: func(at time.Duration) float64 {
		if at >= 2*time.Second && at < 2*time.Second+250*time.Millisecond {
			return 1e3
		}

		return 20e6
	}}
	if brakes := stream(t, path, func(time.Duration) int { return 10_000 }, 4*time.Second); len(brakes) != 0 {
		t.Errorf("brakes = %v, want none after a gap", brakes)
	}
}

func TestBrakeKeepsOffAPathWithRoomAndJitter(t *testing.T) {
	t.Parallel()

	path := &pathModel{
		delay: 30 * time.Millisecond, queue: time.Second, jitter: 40 * time.Millisecond, rnd: rand.New(rand.NewSource(1)),
		rate: func(time.Duration) float64 { return 20e6 },
	}
	// Arrivals out of the link's order would be the jitter's reordering: none on the bench (netem rate).
	if brakes := stream(t, path, func(time.Duration) int { return 15_000 }, 5*time.Second); len(brakes) != 0 {
		t.Errorf("brakes = %v, want none on a path with room", brakes)
	}
}

func TestBrakeBrakesOnceASecondAtMost(t *testing.T) {
	t.Parallel()

	// The path stays at 3 and the stream at 20: the encoder is not cut here, the brake goes on.
	path := &pathModel{delay: 15 * time.Millisecond, queue: 200 * time.Millisecond, rate: func(at time.Duration) float64 {
		if at < time.Second {
			return 25e6
		}

		return 3e6
	}}

	brakes := stream(t, path, func(time.Duration) int { return 20_000 }, 4*time.Second)
	for i := 1; i < len(brakes); i++ {
		if brakes[i].at-brakes[i-1].at < brakeGap {
			t.Fatalf("brakes %v and %v under %v apart", brakes[i-1], brakes[i], brakeGap)
		}
	}

	if len(brakes) < 2 {
		t.Errorf("brakes = %v, want the brake again while the stream stays over the path", brakes)
	}
}

func TestParseFeedbackLaysOutPacketsAndArrivals(t *testing.T) {
	t.Parallel()

	recorder := twcc.NewRecorder(1)
	recorder.Record(1, 10, 1_000_000)
	recorder.Record(1, 12, 1_002_000)

	var fb *rtcp.TransportLayerCC
	for _, p := range recorder.BuildFeedbackPacket() {
		fb, _ = p.(*rtcp.TransportLayerCC)
	}

	got := parseFeedback(fb)
	if len(got) != 3 || !got[0].received || got[1].received || !got[2].received {
		t.Fatalf("packets = %+v, want 10 and 12 received, 11 not", got)
	}

	if d := got[2].arrival - got[0].arrival; d != 2000 {
		t.Errorf("arrivals %d us apart, want 2000", d)
	}
}

func TestBrakeKeepsOffAPathWhoseDelayJumpsWithoutLoss(t *testing.T) {
	t.Parallel()

	// jitter-heavy: 20 Mbit/s, 30 ms, jitter of 80 ms in order — the stream at 8 braked to 0.3-6
	// Mbit/s eight times in 3 min (bench 2026-11-30): a held packet holds the ones after it.
	for seed := int64(1); seed <= 5; seed++ {
		path := &pathModel{
			delay: 30 * time.Millisecond, queue: time.Second, jitter: 160 * time.Millisecond, inOrder: true,
			rnd: rand.New(rand.NewSource(seed)), rate: func(time.Duration) float64 { return 20e6 },
		}
		if brakes := stream(t, path, func(time.Duration) int { return 8_000 }, 10*time.Second); len(brakes) != 0 {
			t.Errorf("seed %d: brakes = %v, want none on a path that loses nothing", seed, brakes)
		}
	}
}

func TestBrakeKeepsOffADipOfThePathWithoutLoss(t *testing.T) {
	t.Parallel()

	// The path's pace dips to 4 Mbit/s for 250 ms each 2 s, the stream at 15: a queue of ~180 ms
	// that drains by itself, nothing lost — no fall to brake for.
	path := &pathModel{delay: 20 * time.Millisecond, queue: time.Second, rate: func(at time.Duration) float64 {
		if at%(2*time.Second) >= time.Second && at%(2*time.Second) < time.Second+250*time.Millisecond {
			return 4e6
		}

		return 20e6
	}}
	if brakes := stream(t, path, func(time.Duration) int { return 15_000 }, 8*time.Second); len(brakes) != 0 {
		t.Errorf("brakes = %v, want none for a dip that drains by itself", brakes)
	}
}

func TestBrakeCutsADeepQueueWithoutLoss(t *testing.T) {
	t.Parallel()

	// bufferbloat: 20 -> 6 Mbit/s under an operator's queue of 3 s, the stream at 15: nothing is
	// lost for seconds, the queue goes past brakeDeep.
	path := &pathModel{delay: 25 * time.Millisecond, queue: 3 * time.Second, rate: func(at time.Duration) float64 {
		if at < 2*time.Second {
			return 20e6
		}

		return 6e6
	}}

	brakes := stream(t, path, func(time.Duration) int { return 15_000 }, 4*time.Second)
	if len(brakes) == 0 || brakes[0].at > 2*time.Second+time.Second {
		t.Fatalf("brakes = %v, want one within a second of the fall", brakes)
	}

	if brakes[0].kbps < 4000 || brakes[0].kbps > 5500 {
		t.Errorf("braked to %d kbit/s, want ~4800", brakes[0].kbps)
	}
}

func TestBrakeMessage(t *testing.T) {
	t.Parallel()

	if got := brakeMessage(2100); got != `{"type":"brake","kbps":2100}` {
		t.Fatalf("brakeMessage(2100) = %s", got)
	}
}
