package gamepad

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/FurmanovVitaliy/uinput"
	"golang.org/x/sys/unix"
)

// A virtual Xbox 360 wired pad, as the kernel's xpad driver shows one: its vendor and product,
// its eleven buttons in xpad's order, sticks of -32768..32767, triggers as axes of 0..255 and
// the d-pad as a hat. Steam, SDL and games know this pad by its ids and map it by that layout;
// a pad of ids of its own, with extra buttons, they took for an unknown one. Like
// xpad's, the pad rumbles: games' rumble goes back to the player's browser.
const (
	xbox360Vendor  = 0x045e
	xbox360Product = 0x028e
	xbox360Version = 0x0114
	// Xbox360Name is the name xpad gives the pad.
	Xbox360Name = "Microsoft X-Box 360 pad"

	evSyn = 0x00
	evKey = 0x01
	evAbs = 0x03

	absX     = 0x00
	absY     = 0x01
	absZ     = 0x02
	absRX    = 0x03
	absRY    = 0x04
	absRZ    = 0x05
	absHat0X = 0x10
	absHat0Y = 0x11

	// xpad's left face button (X) is BTN_X, 0x133, and the top one (Y) BTN_Y, 0x134: the
	// reverse of the positional names uinput gives them.
	btnX = 0x133
	btnY = 0x134

	uiSetEvBit   = 0x40045564
	uiSetKeyBit  = 0x40045565
	uiSetAbsBit  = 0x40045567
	uiSetFFBit   = 0x4004556b
	uiDevCreate  = 0x5501
	uiDevDestroy = 0x5502

	stickMax   = 32767
	triggerMax = 255
	busUSB     = 0x03
	absCount   = 64
)

// xbox360Buttons in the order xpad registers them, which is the order SDL numbers them in.
var xbox360Buttons = []uint16{
	uinput.ButtonSouth, uinput.ButtonEast, btnX, btnY,
	uinput.ButtonBumperLeft, uinput.ButtonBumperRight,
	uinput.ButtonSelect, uinput.ButtonStart, uinput.ButtonMode,
	uinput.ButtonThumbLeft, uinput.ButtonThumbRight,
}

type uinputUserDev struct {
	Name         [80]byte
	Bustype      uint16
	Vendor       uint16
	Product      uint16
	Version      uint16
	FFEffectsMax uint32
	Absmax       [absCount]int32
	Absmin       [absCount]int32
	Absfuzz      [absCount]int32
	Absflat      [absCount]int32
}

type inputEvent struct {
	Sec   int64
	Usec  int64
	Type  uint16
	Code  uint16
	Value int32
}

// Xbox360 is the station's virtual pad of a player.
type Xbox360 struct {
	file *os.File
	mu   sync.Mutex
	ff   *feedback
	// hat is the d-pad: which of up, down, left and right are held.
	up, down, left, right bool
}

// xboxLayoutPads are pads xpad drives with the Xbox 360 layout, which Steam names by their own ids:
// the player's pad of these ids shows under its own name in the session, as on the player's
// machine. The browser is not trusted, so only these ids pass; any other pad stays an Xbox 360 pad.
var xboxLayoutPads = map[[2]uint16]bool{
	{0x045e, 0x028e}: true, // Xbox 360 wired
	{0x045e, 0x02ea}: true, // Xbox One S
	{0x045e, 0x0b12}: true, // Xbox Series X|S
	{0x2dc8, 0x3106}: true, // 8BitDo Ultimate 2.4G and Ultimate C 2.4G
	{0x2dc8, 0x3109}: true, // 8BitDo Ultimate 2 wireless
}

// PadIDs are the vendor and product the virtual pad shows: the player's pad's, given as the
// browser's hex, when it is one of xboxLayoutPads, else the Xbox 360's.
func PadIDs(vendor, product string) (uint16, uint16) {
	var v, p uint16
	if _, err := fmt.Sscanf(vendor+" "+product, "%04x %04x", &v, &p); err == nil && len(vendor) == 4 &&
		len(product) == 4 && xboxLayoutPads[[2]uint16{v, p}] {
		return v, p
	}

	return xbox360Vendor, xbox360Product
}

// Probe reports whether the station can make virtual pads: it opens uinput for writing.
func Probe(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|unix.O_NONBLOCK, 0) //nolint:gosec // G304: the station's own uinput path
	if err != nil {
		return fmt.Errorf("input: open %s: %w", path, err)
	}

	return f.Close()
}

// CreateXbox360 makes a virtual Xbox 360 pad through the uinput device at path; name is the
// name of the input device, which the station finds its event node by; vendor and product are
// its ids (PadIDs).
func CreateXbox360(path, name string, vendor, product uint16) (*Xbox360, error) {
	if len(name) >= 80 {
		return nil, errors.New("input: the name of the pad is too long")
	}

	file, err := os.OpenFile(path, os.O_RDWR|unix.O_NONBLOCK, 0) //nolint:gosec // G304: the station's own uinput path
	if err != nil {
		return nil, fmt.Errorf("input: open %s: %w", path, err)
	}

	pad := &Xbox360{file: file, ff: newFeedback()}
	if err := pad.setup(name, vendor, product); err != nil {
		_ = file.Close()
		return nil, err
	}

	go pad.readFeedback()

	return pad, nil
}

func (p *Xbox360) setup(name string, vendor, product uint16) error {
	ioctl := func(req, arg uintptr) error { return p.ioctl(req, arg) }

	for _, ev := range []uintptr{evKey, evAbs, evFF} {
		if err := ioctl(uiSetEvBit, ev); err != nil {
			return fmt.Errorf("input: register event type %d: %w", ev, err)
		}
	}

	for _, code := range xbox360Buttons {
		if err := ioctl(uiSetKeyBit, uintptr(code)); err != nil {
			return fmt.Errorf("input: register button %#x: %w", code, err)
		}
	}

	if err := ioctl(uiSetFFBit, ffRumble); err != nil {
		return fmt.Errorf("input: register rumble: %w", err)
	}

	dev := uinputUserDev{
		Bustype: busUSB, Vendor: vendor, Product: product, Version: xbox360Version,
		FFEffectsMax: ffEffectsMax,
	}
	copy(dev.Name[:], name)

	axes := map[uint16][2]int32{
		absX: {-stickMax - 1, stickMax}, absY: {-stickMax - 1, stickMax},
		absRX: {-stickMax - 1, stickMax}, absRY: {-stickMax - 1, stickMax},
		absZ: {0, triggerMax}, absRZ: {0, triggerMax},
		absHat0X: {-1, 1}, absHat0Y: {-1, 1},
	}
	for code, limits := range axes {
		if err := ioctl(uiSetAbsBit, uintptr(code)); err != nil {
			return fmt.Errorf("input: register axis %#x: %w", code, err)
		}

		dev.Absmin[code], dev.Absmax[code] = limits[0], limits[1]
	}

	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.LittleEndian, dev); err != nil {
		return err
	}

	if _, err := p.file.Write(buf.Bytes()); err != nil {
		return fmt.Errorf("input: describe the pad: %w", err)
	}

	if err := ioctl(uiDevCreate, 0); err != nil {
		return fmt.Errorf("input: create the pad: %w", err)
	}

	// The kernel makes the event node a moment after the device.
	time.Sleep(200 * time.Millisecond)

	return nil
}

// send writes the events and a report that ends them.
func (p *Xbox360) send(events ...inputEvent) error {
	now := time.Now()

	var buf bytes.Buffer

	for _, ev := range append(events, inputEvent{Type: evSyn}) {
		ev.Sec, ev.Usec = now.Unix(), int64(now.Nanosecond()/1000)
		if err := binary.Write(&buf, binary.LittleEndian, ev); err != nil {
			return err
		}
	}

	_, err := p.file.Write(buf.Bytes())

	return err
}

func (p *Xbox360) button(key int, value int32) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.send(p.buttonEvents(nil, key, value == 1)...)
}

// buttonEvents adds the events of a button to events: the d-pad's buttons move the hat.
func (p *Xbox360) buttonEvents(events []inputEvent, key int, pressed bool) []inputEvent {
	switch key {
	case uinput.ButtonDpadUp:
		p.up = pressed
	case uinput.ButtonDpadDown:
		p.down = pressed
	case uinput.ButtonDpadLeft:
		p.left = pressed
	case uinput.ButtonDpadRight:
		p.right = pressed
	default:
		// The layout already gives X and Y xpad's codes, BTN_X and BTN_Y: swapping
		// them here again put them back the wrong way.
		value := int32(0)
		if pressed {
			value = 1
		}

		return append(events, inputEvent{Type: evKey, Code: uint16(key), Value: value}) //nolint:gosec // G115: button codes fit
	}

	return append(events,
		inputEvent{Type: evAbs, Code: absHat0X, Value: hat(p.left, p.right)},
		inputEvent{Type: evAbs, Code: absHat0Y, Value: hat(p.up, p.down)},
	)
}

// buttonChange is a button the player pressed or let go.
type buttonChange struct {
	key     int
	pressed bool
}

// report sends the buttons and the axes of one state of the player's pad in one report, so a
// game reads the state whole.
func (p *Xbox360) report(buttons []buttonChange, axes []inputEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	events := make([]inputEvent, 0, len(buttons)+len(axes)+2)
	for _, b := range buttons {
		events = p.buttonEvents(events, b.key, b.pressed)
	}

	events = append(events, axes...)
	if len(events) == 0 {
		return nil
	}

	return p.send(events...)
}

func hat(negative, positive bool) int32 {
	switch {
	case negative && !positive:
		return -1
	case positive && !negative:
		return 1
	default:
		return 0
	}
}

func stick(value float32) int32 {
	return int32(max(-1, min(1, value)) * stickMax)
}

func trigger(value float32) int32 {
	return int32(max(0, min(1, value)) * triggerMax)
}

func (p *Xbox360) axes(events ...inputEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.send(events...)
}

// ButtonDown is uinput.Gamepad's ButtonDown.
func (p *Xbox360) ButtonDown(key int) error { return p.button(key, 1) }

// ButtonUp is uinput.Gamepad's ButtonUp.
func (p *Xbox360) ButtonUp(key int) error { return p.button(key, 0) }

// ButtonPress is uinput.Gamepad's ButtonPress.
func (p *Xbox360) ButtonPress(key int) error {
	if err := p.ButtonDown(key); err != nil {
		return err
	}

	return p.ButtonUp(key)
}

// LeftStickMoveX is uinput.Gamepad's LeftStickMoveX.
func (p *Xbox360) LeftStickMoveX(v float32) error {
	return p.axes(inputEvent{Type: evAbs, Code: absX, Value: stick(v)})
}

// LeftStickMoveY is uinput.Gamepad's LeftStickMoveY.
func (p *Xbox360) LeftStickMoveY(v float32) error {
	return p.axes(inputEvent{Type: evAbs, Code: absY, Value: stick(v)})
}

// RightStickMoveX is uinput.Gamepad's RightStickMoveX.
func (p *Xbox360) RightStickMoveX(v float32) error {
	return p.axes(inputEvent{Type: evAbs, Code: absRX, Value: stick(v)})
}

// RightStickMoveY is uinput.Gamepad's RightStickMoveY.
func (p *Xbox360) RightStickMoveY(v float32) error {
	return p.axes(inputEvent{Type: evAbs, Code: absRY, Value: stick(v)})
}

// LeftStickMove is uinput.Gamepad's LeftStickMove.
func (p *Xbox360) LeftStickMove(x, y float32) error {
	return p.axes(inputEvent{Type: evAbs, Code: absX, Value: stick(x)}, inputEvent{Type: evAbs, Code: absY, Value: stick(y)})
}

// RightStickMove is uinput.Gamepad's RightStickMove.
func (p *Xbox360) RightStickMove(x, y float32) error {
	return p.axes(inputEvent{Type: evAbs, Code: absRX, Value: stick(x)}, inputEvent{Type: evAbs, Code: absRY, Value: stick(y)})
}

// LeftTriggerPress is uinput.Gamepad's LeftTriggerPress.
func (p *Xbox360) LeftTriggerPress(v float32) error {
	return p.axes(inputEvent{Type: evAbs, Code: absZ, Value: trigger(v)})
}

// RightTriggerPress is uinput.Gamepad's RightTriggerPress.
func (p *Xbox360) RightTriggerPress(v float32) error {
	return p.axes(inputEvent{Type: evAbs, Code: absRZ, Value: trigger(v)})
}

// HatPress is uinput.Gamepad's HatPress.
func (p *Xbox360) HatPress(direction uinput.HatDirection) error {
	return p.ButtonDown(hatButton(direction))
}

// HatRelease is uinput.Gamepad's HatRelease.
func (p *Xbox360) HatRelease(direction uinput.HatDirection) error {
	return p.ButtonUp(hatButton(direction))
}

func hatButton(direction uinput.HatDirection) int {
	switch direction {
	case uinput.HatUp:
		return uinput.ButtonDpadUp
	case uinput.HatDown:
		return uinput.ButtonDpadDown
	case uinput.HatLeft:
		return uinput.ButtonDpadLeft
	default:
		return uinput.ButtonDpadRight
	}
}

// Close is uinput.Gamepad's Close.
func (p *Xbox360) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	_ = p.ioctl(uiDevDestroy, 0)
	p.ff.close()

	return p.file.Close()
}

// ioctl goes through the file's raw connection: Fd would put the file in blocking mode, and a
// blocked read of the rumble would then outlive Close.
func (p *Xbox360) ioctl(req, arg uintptr) error {
	conn, err := p.file.SyscallConn()
	if err != nil {
		return err
	}

	var errno syscall.Errno

	if err := conn.Control(func(fd uintptr) {
		_, _, errno = unix.Syscall(unix.SYS_IOCTL, fd, req, arg)
	}); err != nil {
		return err
	}

	if errno != 0 {
		return errno
	}

	return nil
}
