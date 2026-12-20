package sessions

import (
	"errors"
	"log/slog"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
)

// The player's browser sees what the network does to the stream and asks for a bitrate on the
// input channel; a browser that lost the picture asks for a key frame. Both go to the encoder
// in the container as lines on a socket the station listens on.

// VideoControlSocketName is the socket the station listens on for the container's encoder.
const VideoControlSocketName = "video-ctl.sock"

// The encoder starts anew with a key frame on either command, and a key frame is many times
// an ordinary one: neither is passed on more often than this.
const (
	bitrateInterval  = 500 * time.Millisecond
	keyframeInterval = time.Second
)

// After the station's brake the browser's requests stay under a ceiling of the station's own: flat
// for brakeHold while the path's queue drains, then rising by brakeRise a second until it meets
// them. The page does not see the fall the brake caught — its frames came on time under it — and a
// hold of 2 s let its request of 6 Mbit/s through into a path of 3: a second fall 6 s after the
// first, 3.4 s in freezes (bench 2026-12-17, cliff). The ceiling stands while the path's queue is over
// brakeQueueStand (pathQueue): rising by time alone, at 10 % a second, it went over the path again
// 5-6 s on, and took 20 s back up to a path of 25 Mbit/s.
//
// So the ceiling goes as the browser's own regulator does (GCC): fast, brakeRise a second, up to the
// knee — what the path delivered at the last brake or step down; carefully over it, brakeNearRise a
// second for brakeNear; then fast again, the path may have come back. A queue over brakeQueueStand
// steps it down by brakeStepDown, once in brakeStepGap: standing where it was, it stood over a path it
// had already gone over (bench 2026-12-17, cliff: 1.74 -> 3.4 Mbit/s in 4 s into a path of 3).
//
// The queue is the least of brakeStepGap: a queue the stream makes holds every packet, the least
// too; noise of the path's own — a Wi-Fi's retries — leaves some packets through at once. Taken
// packet by packet, a noisy Wi-Fi's 40-50 ms at any bitrate stepped the ceiling down 96 times, from
// 15 Mbit/s to the floor, on a path the page kept at 15 (bench 2026-12-17, wifi-noisy).
const (
	brakeHold       = time.Second
	brakeRise       = 1.25
	brakeNearRise   = 1.05
	brakeNear       = 3 * time.Second
	brakeQueueStand = 40 * time.Millisecond
	brakeStepDown   = 0.9
	brakeStepGap    = 500 * time.Millisecond
	// brakeDelivered is the share of what the path delivered the brake cuts to (wrtc brake.go, brakeTo).
	brakeDelivered = 0.8
)

// startBitrate, in kbit/s, is where a new connection of the player starts, and the browser
// takes it up from there (frontend/src/play/bitrate.ts, BITRATE.directStart): the station's
// most was too much for a phone that came over from another network, and 10 Mbit/s
// for its first 2-3 s over 4G that took 8.
const startBitrate = 6_000

// floorBitrate, in kbit/s, is the least a player's browser may ask for, at the low frame rate.
const floorBitrate = 1_000

// reconnectMemory is how long after the browser's last request a new connection of the player
// starts from it: no higher, at the frame rate it chose. A page that connected again after its
// 4G path fell got startBitrate at 60 fps of a path that had just held under 3 Mbit/s, and asked
// for nothing until its data channel opened 27 s later. The page
// starts the same way (frontend/src/play/bitrate.ts, BITRATE.reconnectMemoryMs).
const reconnectMemory = 2 * time.Minute

// A player who left the frame rate to the station gets the full one over the least, the low one
// under it, and the full one back autoFullOver over the least: a request at the edge
// does not switch the rate each second. The full rate is the smaller delay: a frame half the size
// is half as long on the path and waits half as long to go — from capture to the screen 53 ms at
// 60 fps against 78 at 30 on the same path. Auto held 30 under 10
// Mbit/s and 60 only after 10 minutes at 15 while the station's Wi-Fi sent at most ~2100 packets
// a second; it now sends 60 fps at 25 Mbit/s.
const autoFullOver = 1_000

// lowFPS is the frame rate of a stream the browser asks to go under the station's least
// bitrate: there the bitrate a frame gets doubles. The stream goes back to the
// session's own rate when the browser asks for twice the least, where a frame gets as much.
const lowFPS = 30

// videoControl is the channel to the session's encoder; nil without a socket directory
// (network mode host), where the encoder keeps the bitrate it started with.
type videoControl struct {
	helper *helperChannel
	// min and max are the bitrates, in kbit/s, a player may get: the browser is not trusted
	// with the station's network.
	min, max int
	// start is the bitrate a new connection gets: startBitrate within min and max.
	start int
	// maxFPS is the session's frame rate, the encoder's at the start.
	maxFPS int
	// uplink is the station's way out the sessions share; nil shares nothing.
	uplink *uplink

	// codec and bitrate are the stream's: what the encoder has, or gets when it connects. The
	// encoder of a new container connects seconds after the browser took its codec, and one
	// that connects again starts anew with H.264 at max.
	mu           sync.Mutex
	codec        string
	bitrate      int
	fps          int
	lastBitrate  time.Time
	lastKeyframe time.Time
	// asked, choice and askedAt are the browser's last request, within the station's limits:
	// a new connection soon after starts from it (reconnectMemory).
	asked   int
	choice  string
	askedAt time.Time
	// brakeKbps, set at brakeAt, is the station's ceiling over the browser's requests after its
	// brake (wrtc brake.go); 0 for none. It rises after brakeHold (brakeCeiling).
	brakeKbps int
	brakeAt   time.Time
	// brakeKnee, in kbit/s, is what the path delivered at the last brake or step down; brakeStep is
	// when the ceiling last stepped down.
	brakeKnee float64
	brakeStep time.Time
	// log, when set, tells the ceiling's steps and each bitrate it held a request under.
	log *slog.Logger
	// queueLeast is the least queue pathQueue was told since queueLeastAt (brakeStepGap).
	queueLeast   time.Duration
	queueLeastAt time.Time
	// queueMost is the most queue pathQueue was told since queueAt; told each second.
	queueMost time.Duration
	queueAt   time.Time
}

// listenVideoControl binds the encoder's socket; the encoder starts with H.264 at max and at
// the session's frame rate. shared is the station's uplink the session takes its part of.
func listenVideoControl(dir string, minBitrate, maxBitrate, fps int, shared *uplink) (*videoControl, error) {
	minBitrate = min(minBitrate, maxBitrate)
	start := max(min(startBitrate, maxBitrate), minBitrate)

	v := &videoControl{
		min: minBitrate, max: maxBitrate, start: start, maxFPS: fps,
		bitrate: maxBitrate, fps: fps, codec: wrtc.CodecH264, uplink: shared,
	}

	helper, err := listenHelper(dir, VideoControlSocketName, v.encoderConnected)
	if err != nil {
		return nil, err
	}

	v.helper = helper

	return v, nil
}

// encoderConnected gives a connection of the encoder the stream's codec and bitrate. A line it
// did not get is given again on its next connection.
func (v *videoControl) encoderConnected(helper *helperChannel) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.codec != wrtc.CodecH264 {
		_ = helper.send("codec " + v.codec)
	}

	if v.bitrate != v.max {
		_ = helper.send("bitrate " + strconv.Itoa(v.bitrate))
	}

	if v.fps != v.maxFPS {
		_ = helper.send("fps " + strconv.Itoa(v.fps))
	}
}

// delivered tells whether a line is the encoder's: sent, or to be sent when it connects.
func delivered(err error) bool {
	return err == nil || errors.Is(err, errNoHelper)
}

// setBitrate asks the encoder for the bitrate, kept within the station's limits. A change a
// connected encoder did not get is asked again by the browser's next message.
// Under the least, the frame rate goes down instead; it comes back at twice the least,
// or at the least itself when the player chose fast (full); low keeps it down at any
// bitrate.
func (v *videoControl) setBitrate(asked int, fpsChoice string) {
	if v == nil {
		return
	}

	// Under the least the frame rate halves and the bitrate goes on down to floorBitrate: a 4G
	// path that fell to 2 Mbit/s still got 3 at 30 fps and stayed choked.
	floor := min(v.min, floorBitrate)
	kbps := max(floor, min(asked, v.max))
	request := kbps
	share, others := v.uplink.share(v, kbps)
	kbps = max(floor, min(kbps, share))

	v.squeezeOthers(others)

	v.mu.Lock()
	defer v.mu.Unlock()

	now := time.Now()
	v.asked, v.choice, v.askedAt = request, fpsChoice, now

	if now.Sub(v.lastBitrate) < bitrateInterval {
		return
	}

	// The ceiling goes only when it rose to the station's most: a request under it is no sign of
	// room — after a fall the page cuts too, and took a ceiling it went under for gone, then rose
	// blind to 13 Mbit/s into a path of 3 (bench 2026-12-17, cliff).
	if ceiling, on := v.brakeCeiling(now); on && ceiling >= v.max {
		v.brakeKbps = 0
	} else if on {
		if ceiling < kbps && v.log != nil {
			v.log.Info("the station's ceiling", slog.Int("asked_kbps", kbps), slog.Int("ceiling_kbps", ceiling),
				slog.Float64("knee_kbps", v.brakeKnee))
		}

		kbps = min(kbps, ceiling)
	}

	fps := v.frameRate(asked, fpsChoice)

	if fps != v.fps && delivered(v.helper.send("fps "+strconv.Itoa(fps))) {
		v.fps, v.lastBitrate = fps, now
	}

	if kbps != v.bitrate && delivered(v.helper.send("bitrate "+strconv.Itoa(kbps))) {
		v.bitrate, v.lastBitrate = kbps, now
	}
}

// frameRate is the frame rate for a request; v.mu held. Auto: the low rate under the least, the
// full one back autoFullOver over it — apart, so that a bitrate at the edge does not switch the rate.
func (v *videoControl) frameRate(asked int, fpsChoice string) int {
	switch {
	case asked < v.min || fpsChoice == fpsLow:
		return min(lowFPS, v.maxFPS)
	case fpsChoice == fpsFull, asked >= min(v.min+autoFullOver, v.max):
		return v.maxFPS
	}

	return v.fps
}

// useCodec moves the encoder to the codec the player's browser took; the encoder
// starts it with a key frame.
func (v *videoControl) useCodec(codec string) {
	if v == nil {
		return
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	if codec == v.codec {
		return
	}

	if delivered(v.helper.send("codec " + codec)) {
		v.codec, v.lastKeyframe = codec, time.Now()
	}
}

// restart puts the encoder at the start bitrate for a new connection of the player and
// starts its picture with a key frame; soon after the browser's last request (reconnectMemory),
// no higher than that and at the frame rate it chose — the same path, most likely, that the last
// connection was brought down on. Later the last bitrate says nothing of the new path.
// The frame rate is the request's rule for the start: auto's full one at the start bitrate.
func (v *videoControl) restart() {
	if v == nil {
		return
	}

	now := time.Now()

	v.mu.Lock()

	want, choice := v.start, ""
	if !v.askedAt.IsZero() && now.Sub(v.askedAt) < reconnectMemory {
		want, choice = min(want, v.asked), v.choice
	}
	v.mu.Unlock()

	share, others := v.uplink.share(v, want)
	start := min(want, max(v.min, min(v.start, share)))
	v.squeezeOthers(others)

	v.mu.Lock()

	if fps := v.frameRate(start, choice); v.fps != fps && delivered(v.helper.send("fps "+strconv.Itoa(fps))) {
		v.fps = fps
	}

	if v.bitrate != start && delivered(v.helper.send("bitrate "+strconv.Itoa(start))) {
		// A change of bitrate starts the encoder anew with a key frame.
		v.bitrate, v.lastBitrate, v.lastKeyframe = start, time.Now(), time.Now()
		v.mu.Unlock()

		return
	}

	v.lastKeyframe = time.Time{}
	v.mu.Unlock()
	v.keyframe()
}

// keyframe asks the encoder to make the next frame a key frame.
func (v *videoControl) keyframe() {
	if v == nil {
		return
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	now := time.Now()
	if now.Sub(v.lastKeyframe) < keyframeInterval {
		return
	}

	if v.helper.send("keyframe") == nil {
		v.lastKeyframe = now
	}
}

func (v *videoControl) close() {
	if v != nil {
		v.uplink.leave(v)
		v.helper.close()
	}
}

// idle gives the session's share of the uplink back while its player is away.
func (v *videoControl) idle() {
	if v != nil {
		v.uplink.leave(v)
	}
}

// squeezeOthers brings the other sessions down to their new shares at once: a player who
// connects should not wait for the others' browsers to ask again.
func (v *videoControl) squeezeOthers(shares map[*videoControl]int) {
	for o, share := range shares {
		if o != v {
			o.squeeze(share)
		}
	}
}

// brake cuts the encoder's bitrate at once when it is over kbps, and holds the browser's requests
// under it for brakeHold: the station saw the path fall before the browser's regulator did. It
// returns the bitrate it cut to, 0 when it did not cut.
//
// It cuts no lower than the session's least (session.video.min_bitrate): when the path stops
// altogether, what it delivered in the last moments says nothing of how wide it is, and the brake
// cut to 1.25 Mbit/s a path that came back at 8, from which the page climbed for a minute (bench
// 2026-12-17, 4g-stall-storm). Under the least the page goes on down itself, by its own frames.
func (v *videoControl) brake(kbps int) int {
	if v == nil {
		return 0
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	kbps = max(v.min, kbps)
	if v.bitrate <= kbps {
		return 0
	}

	if !delivered(v.helper.send("bitrate " + strconv.Itoa(kbps))) {
		return 0
	}

	now := time.Now()
	v.bitrate, v.lastBitrate = kbps, now
	v.brakeKbps, v.brakeAt, v.brakeKnee = kbps, now, float64(kbps)/brakeDelivered

	return kbps
}

// pathQueue takes the path's queue: the least of brakeStepGap over brakeQueueStand steps the
// ceiling after a brake down by brakeStepDown.
func (v *videoControl) pathQueue(queue time.Duration) {
	if v == nil {
		return
	}

	v.pathQueueAt(queue, time.Now())
}

func (v *videoControl) pathQueueAt(queue time.Duration, now time.Time) {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.queueMost = max(v.queueMost, queue)
	if now.Sub(v.queueAt) >= time.Second {
		if v.log != nil && !v.queueAt.IsZero() {
			v.log.Info("the path's queue", slog.Int64("most_ms", v.queueMost.Milliseconds()), slog.Int("bitrate_kbps", v.bitrate))
		}

		v.queueMost, v.queueAt = 0, now
	}

	if v.queueLeastAt.IsZero() || queue < v.queueLeast {
		v.queueLeast = queue
	}

	if v.queueLeastAt.IsZero() {
		v.queueLeastAt = now
	}

	if now.Sub(v.queueLeastAt) < brakeStepGap {
		return
	}

	queue = v.queueLeast
	v.queueLeastAt = time.Time{}

	if queue <= brakeQueueStand {
		return
	}

	if ceiling, on := v.brakeCeiling(now); on {
		down := max(int(float64(ceiling)*brakeStepDown), min(v.min, floorBitrate))

		v.brakeKbps, v.brakeAt, v.brakeKnee, v.brakeStep = down, now.Add(-brakeHold), float64(down), now
		if v.log != nil {
			v.log.Info("the station's ceiling steps down", slog.Int("kbps", down), slog.Int64("queue_ms", queue.Milliseconds()))
		}
	}
}

// brakeCeiling is the station's ceiling over the browser's requests at now, and whether there is
// one; v.mu held.
func (v *videoControl) brakeCeiling(now time.Time) (int, bool) {
	if v.brakeKbps == 0 {
		return 0, false
	}

	rising := (now.Sub(v.brakeAt) - brakeHold).Seconds()
	if rising <= 0 {
		return v.brakeKbps, true
	}

	from := float64(v.brakeKbps)

	toKnee := 0.0
	if v.brakeKnee > from {
		toKnee = math.Log(v.brakeKnee/from) / math.Log(brakeRise)
	}

	if rising <= toKnee {
		return int(from * math.Pow(brakeRise, rising)), true
	}

	over := rising - toKnee
	near := min(over, brakeNear.Seconds())

	return int(max(from, v.brakeKnee) * math.Pow(brakeNearRise, near) * math.Pow(brakeRise, over-near)), true
}

// squeeze lowers the encoder's bitrate to the share when it is over it.
func (v *videoControl) squeeze(share int) {
	v.mu.Lock()
	defer v.mu.Unlock()

	kbps := max(v.min, share)
	if v.bitrate > kbps && delivered(v.helper.send("bitrate "+strconv.Itoa(kbps))) {
		v.bitrate, v.lastBitrate = kbps, time.Now()
	}
}
