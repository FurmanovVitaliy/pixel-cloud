package gamepad

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/confkit"
)

// ErrDeviceNotFound is a pad whose event node did not appear.
var ErrDeviceNotFound = errors.New("the pad's event node is not there")

// Pad is a player's virtual pad: an Xbox 360 pad through uinput, its event node for the session's
// container, and the processor that turns the player's messages into its events.
type Pad struct {
	evdevPath string
	device    *Xbox360
	processor *gamepadProcessor
}

// EvdevPath is the pad's event node, which the session's container gets.
func (p *Pad) EvdevPath() string { return p.evdevPath }

// HandleInput moves the pad as the player's message says.
func (p *Pad) HandleInput(ctx context.Context, data []byte) { p.processor.ProcessInput(ctx, data) }

// Feedback hands the pad the sender of a new pad channel: the game's rumble goes there.
func (p *Pad) Feedback(send func(data []byte) error) { p.processor.Feedback(send) }

// Pads makes the players' virtual pads, each with the layout of the player's own pad when the
// station has one (config/inputs/controllers), else the built-in one.
type Pads struct {
	log    *slog.Logger
	uinput string

	mu      sync.RWMutex
	layouts map[string]ExternalControllerConfig // vendor:product
	pads    map[*Pad]struct{}
}

// NewPads makes pads through the uinput device at path.
func NewPads(log *slog.Logger, path string) *Pads {
	return &Pads{
		log:     log.With(slog.String("component", "gamepads")),
		uinput:  path,
		layouts: map[string]ExternalControllerConfig{},
		pads:    map[*Pad]struct{}{},
	}
}

// Load reads the pads' layouts in dirs; none is not an error: every pad gets the built-in one.
func (p *Pads) Load(dirs ...string) error {
	layouts, err := confkit.LoadOptionalJSONs[ExternalControllerConfig](dirs)
	if err != nil {
		return err
	}

	if len(layouts) == 0 {
		p.log.Warn("no gamepad layouts found, every pad takes the built-in one", slog.Any("dirs", dirs))
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	for _, l := range layouts {
		p.layouts[l.Vendor+":"+l.Product] = l
	}

	return nil
}

// Take makes the user's pad: an Xbox 360 pad as xpad shows one, which Steam, SDL and games know,
// under the player's pad's ids when it has the same layout.
func (p *Pads) Take(ctx context.Context, user, vendor, product string) (*Pad, error) {
	name := "virtual-gamepad-" + user
	padVendor, padProduct := PadIDs(vendor, product)

	device, err := CreateXbox360(p.uinput, name, padVendor, padProduct)
	if err != nil {
		return nil, fmt.Errorf("gamepad of %s: %w", user, err)
	}

	evdev, err := findEvdevPath(name)
	if err != nil {
		_ = device.Close()
		return nil, fmt.Errorf("gamepad of %s: %w", user, err)
	}

	layout, err := ConvertExternalConfig(p.layout(vendor, product))
	if err != nil {
		_ = device.Close()
		return nil, fmt.Errorf("gamepad of %s: %w", user, err)
	}

	pad := &Pad{evdevPath: evdev, device: device, processor: NewGamepadProcessor(p.log, device, layout)}

	p.mu.Lock()
	p.pads[pad] = struct{}{}
	p.mu.Unlock()

	p.log.DebugContext(ctx, "made a gamepad", slog.String("evdev_path", evdev),
		slog.String("vendor", vendor), slog.String("product", product))

	return pad, nil
}

// Give closes the pad: its device leaves the station.
func (p *Pads) Give(pad *Pad) error {
	p.mu.Lock()
	_, ok := p.pads[pad]
	delete(p.pads, pad)
	p.mu.Unlock()

	if !ok {
		return errors.New("the pad is not the station's")
	}

	return pad.device.Close()
}

// getGamepadConfig returns the gamepad configuration for the given vendor and product.
func (p *Pads) layout(vendor, product string) ExternalControllerConfig {
	p.mu.RLock()
	defer p.mu.RUnlock()

	config, ok := p.layouts[vendor+":"+product]
	if ok {
		return config
	}

	config, ok = p.layouts[vendor+":"+"default"]
	if ok {
		return config
	}

	// Return default configuration
	return ExternalControllerConfig{
		Name:    "Default Controller",
		Vendor:  "default",
		Product: "default",
		Buttons: map[string]string{
			"btn0":  "ButtonSouth",
			"btn1":  "ButtonEast",
			"btn2":  "ButtonWest",
			"btn3":  "ButtonNorth",
			"btn4":  "ButtonBumperLeft",
			"btn5":  "ButtonBumperRight",
			"btn8":  "ButtonSelect",
			"btn9":  "ButtonStart",
			"btn10": "ButtonThumbLeft",
			"btn11": "ButtonThumbRight",
			"btn12": "ButtonDpadUp",
			"btn13": "ButtonDpadDown",
			"btn14": "ButtonDpadLeft",
			"btn15": "ButtonDpadRight",
			"btn16": "ButtonMode",
		},
		Sticks: struct {
			Left  string `json:"left"`
			Right string `json:"right"`
		}{
			Left:  "axes0",
			Right: "axes1",
		},
		Triggers: struct {
			Left  string `json:"left"`
			Right string `json:"right"`
		}{
			// The browser sends the triggers as btn6 and btn7 of the Standard Gamepad layout.
			Left:  "btn6",
			Right: "btn7",
		},
	}
}

// evdevWait is how long the event node of a device just made may take to appear in /dev.
const evdevWait = 2 * time.Second

// findEvdevPath finds the evdev path for a device by name.
func findEvdevPath(name string) (string, error) {
	return findEvdevPathIn("/sys/class/input", "/dev/input", name)
}

// findEvdevPathIn reads the devices' names from sysfs, which anyone may read: opening the event
// nodes to ask their names takes the input group, and the station's user is not in it. udev makes
// the node in /dev a moment after the device appears in sysfs.
func findEvdevPathIn(sysDir, devDir, name string) (string, error) {
	notFound := fmt.Errorf("%w: %s", ErrDeviceNotFound, name)

	names, err := filepath.Glob(filepath.Join(sysDir, "event*", "device", "name"))
	if err != nil {
		return "", fmt.Errorf("%w: %w", notFound, err)
	}

	for _, file := range names {
		//nolint:gosec // G304: the path is built by the station from its config and its own directories
		data, err := os.ReadFile(file)
		if err != nil || strings.TrimSpace(string(data)) != name {
			continue
		}

		event := filepath.Base(filepath.Dir(filepath.Dir(file)))

		node := filepath.Join(devDir, event)
		for deadline := time.Now().Add(evdevWait); ; time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(node); err == nil {
				return node, nil
			}

			if time.Now().After(deadline) {
				return "", notFound
			}
		}
	}

	return "", notFound
}
