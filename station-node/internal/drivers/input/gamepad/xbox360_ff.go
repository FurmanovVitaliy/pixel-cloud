package gamepad

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

// The rumble of the virtual pad. A game uploads an effect through the kernel, which
// asks the pad's uinput file for it (UI_FF_UPLOAD), then plays and stops it by an EV_FF event of
// the effect's id. The pad hands what plays to the player's browser on the pad channel.
const (
	evFF       = 0x15
	evUinput   = 0x0101
	ffRumble   = 0x50
	uiFFUpload = 1
	uiFFErase  = 2

	ffEffectsMax = 16

	// _IOWR/_IOW('U', 200..203) of struct uinput_ff_upload (104 bytes) and uinput_ff_erase (12).
	uiBeginFFUpload = 0xc06855c8
	uiEndFFUpload   = 0x406855c9
	uiBeginFFErase  = 0xc00c55ca
	uiEndFFErase    = 0x400c55cb

	// feedbackChunk is the longest rumble one message asks for: the pad channel loses messages,
	// and a lost stop must not leave the player's pad rumbling for long. A longer rumble is asked
	// again every feedbackRepeat.
	feedbackChunk  = time.Second
	feedbackRepeat = 500 * time.Millisecond

	inputEventSize = 24
)

// ffEffect is struct ff_effect of linux/input.h on 64-bit Linux: the union starts at 16, where
// ff_rumble_effect has its strong and its weak magnitude.
type ffEffect struct {
	Type            uint16
	ID              int16
	Direction       uint16
	TriggerButton   uint16
	TriggerInterval uint16
	ReplayLength    uint16
	ReplayDelay     uint16
	_               uint16
	U               [32]byte
}

type ffUpload struct {
	RequestID uint32
	Retval    int32
	Effect    ffEffect
	Old       ffEffect
}

type ffErase struct {
	RequestID uint32
	Retval    int32
	EffectID  uint32
}

// rumbleMessage is what the browser plays: magnitudes of 0..1 for ms; ms 0 stops the rumble.
type rumbleMessage struct {
	Type   string  `json:"type"`
	Strong float64 `json:"strong"`
	Weak   float64 `json:"weak"`
	Ms     int     `json:"ms"`
}

type rumble struct {
	strong, weak uint16
	// length is how long the effect plays; zero is until it is stopped.
	length time.Duration
}

type feedback struct {
	mu      sync.Mutex
	effects map[int16]rumble
	send    func(data []byte) error
	playing *rumble
	until   time.Time
	timer   *time.Timer
	closed  bool
}

func newFeedback() *feedback {
	return &feedback{effects: make(map[int16]rumble)}
}

// SetFeedback gives the pad the sender of the player's pad channel; the rumble goes there from
// then on. Nil sends it nowhere.
func (p *Xbox360) SetFeedback(send func(data []byte) error) {
	p.ff.mu.Lock()
	defer p.ff.mu.Unlock()

	p.ff.send = send
}

// readFeedback answers the kernel's requests of the pad until the pad is closed.
func (p *Xbox360) readFeedback() {
	buf := make([]byte, inputEventSize)

	for {
		if _, err := io.ReadFull(p.file, buf); err != nil {
			// Closed, or the device is gone: nothing more will come.
			if errors.Is(err, os.ErrClosed) || errors.Is(err, io.EOF) {
				return
			}

			time.Sleep(10 * time.Millisecond)

			continue
		}

		typ := binary.LittleEndian.Uint16(buf[16:])
		code := binary.LittleEndian.Uint16(buf[18:])
		value := int32(binary.LittleEndian.Uint32(buf[20:])) //nolint:gosec // G115: the kernel's s32

		switch {
		case typ == evUinput && code == uiFFUpload:
			p.upload(uint32(value)) //nolint:gosec // G115: the request id
		case typ == evUinput && code == uiFFErase:
			p.erase(uint32(value)) //nolint:gosec // G115: the request id
		case typ == evFF:
			p.ff.play(int16(code), value > 0) //nolint:gosec // G115: effect ids are below ffEffectsMax
		}
	}
}

func (p *Xbox360) upload(request uint32) {
	up := &ffUpload{RequestID: request}
	//nolint:gosec // G103: the kernel fills the struct in place
	if p.ioctl(uiBeginFFUpload, uintptr(unsafe.Pointer(up))) != nil {
		return
	}

	if up.Effect.Type == ffRumble {
		p.ff.store(up.Effect.ID, rumble{
			strong: binary.LittleEndian.Uint16(up.Effect.U[0:]),
			weak:   binary.LittleEndian.Uint16(up.Effect.U[2:]),
			length: time.Duration(up.Effect.ReplayLength) * time.Millisecond,
		})
	}

	up.Retval = 0
	_ = p.ioctl(uiEndFFUpload, uintptr(unsafe.Pointer(up))) //nolint:gosec // G103: as above
	runtime.KeepAlive(up)
}

func (p *Xbox360) erase(request uint32) {
	er := &ffErase{RequestID: request}
	//nolint:gosec // G103: the kernel fills the struct in place
	if p.ioctl(uiBeginFFErase, uintptr(unsafe.Pointer(er))) != nil {
		return
	}

	p.ff.erase(int16(er.EffectID)) //nolint:gosec // G115: effect ids are below ffEffectsMax

	er.Retval = 0
	_ = p.ioctl(uiEndFFErase, uintptr(unsafe.Pointer(er))) //nolint:gosec // G103: as above
	runtime.KeepAlive(er)
}

func (f *feedback) store(id int16, r rumble) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.effects[id] = r
}

func (f *feedback) erase(id int16) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.effects, id)
}

// play starts or stops the effect: one rumble at a time, as xpad has, the last one started.
func (f *feedback) play(id int16, on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	r, known := f.effects[id]
	if !on || !known {
		if f.playing != nil {
			f.stopLocked()
		}

		return
	}

	f.playing = &r
	f.until = time.Time{}

	if r.length > 0 {
		f.until = time.Now().Add(r.length)
	}

	f.sendLocked()
}

// sendLocked asks the browser for the rest of the playing rumble, at most a chunk of it, and
// asks again before the chunk ends while more is left.
func (f *feedback) sendLocked() {
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}

	if f.closed || f.playing == nil {
		return
	}

	left := feedbackChunk
	if !f.until.IsZero() {
		left = min(left, time.Until(f.until))
	}

	if left <= 0 {
		f.playing = nil
		f.emitLocked(rumbleMessage{Type: "rumble"})

		return
	}

	f.emitLocked(rumbleMessage{
		Type:   "rumble",
		Strong: magnitude(f.playing.strong),
		Weak:   magnitude(f.playing.weak),
		Ms:     int(left / time.Millisecond),
	})

	if f.until.IsZero() || time.Until(f.until) > feedbackRepeat {
		f.timer = time.AfterFunc(feedbackRepeat, func() {
			f.mu.Lock()
			defer f.mu.Unlock()

			f.sendLocked()
		})
	}
}

func (f *feedback) stopLocked() {
	f.playing = nil
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}

	f.emitLocked(rumbleMessage{Type: "rumble"})
}

func (f *feedback) emitLocked(msg rumbleMessage) {
	if f.send == nil {
		return
	}

	data, err := json.Marshal(msg)
	if err != nil {
		return
	}

	// A closed channel loses the rumble; the next connection gets the next one.
	_ = f.send(data)
}

func (f *feedback) close() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.closed = true
	f.playing = nil

	if f.timer != nil {
		f.timer.Stop()
	}
}

func magnitude(v uint16) float64 {
	return math.Round(float64(v)/math.MaxUint16*1000) / 1000
}
