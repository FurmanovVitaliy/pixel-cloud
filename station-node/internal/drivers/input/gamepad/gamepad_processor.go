package gamepad

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"sync"
)

// gamepadProcessor turns the player's pad states into reports of the virtual pad. Each message
// is the whole state; the pad channel loses and reorders them, so the browser numbers
// them (seq) and sends the state again while it holds still, and an older number than the last
// one is dropped.
type gamepadProcessor struct {
	log    *slog.Logger
	device *Xbox360
	config ControllerConfig
	// keys are the layout's JSON keys of buttons in a fixed order: one report presses them in
	// the same order each time.
	keys []string

	mu      sync.Mutex
	seq     float64
	buttons map[int]bool
	axes    map[uint16]int32
}

// NewGamepadProcessor creates a new gamepad processor.
//
//nolint:revive // unexported-return: callers use the processor only through its methods
func NewGamepadProcessor(log *slog.Logger, device *Xbox360, config ControllerConfig) *gamepadProcessor {
	keys := make([]string, 0, len(config.Buttons))
	for key := range config.Buttons {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return &gamepadProcessor{
		log:     log,
		device:  device,
		config:  config,
		keys:    keys,
		buttons: make(map[int]bool),
		axes:    make(map[uint16]int32),
	}
}

func (p *gamepadProcessor) ProcessInput(ctx context.Context, data []byte) {
	const op = "inputprocessing.gamepadProcessor.ProcessInput"

	log := p.log.With("op", op)

	var input map[string]any
	if err := json.Unmarshal(data, &input); err != nil {
		log.WarnContext(ctx, "failed to unmarshal input", slog.Any("error", err), slog.String("input", string(data)))

		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if seq, ok := input["seq"].(float64); ok {
		if seq <= p.seq {
			return
		}

		p.seq = seq
	}

	if err := p.device.report(p.changedButtons(input), p.changedAxes(input)); err != nil {
		log.WarnContext(ctx, "virtual gamepad rejected the state", slog.Any("error", err))
	}
}

// Feedback gives the pad the sender of a new pad channel: the rumble goes there. The
// new channel's browser numbers its states from its own start.
func (p *gamepadProcessor) Feedback(send func(data []byte) error) {
	p.mu.Lock()
	p.seq = 0
	p.mu.Unlock()

	p.device.SetFeedback(send)
}

func (p *gamepadProcessor) changedButtons(input map[string]any) []buttonChange {
	var changes []buttonChange

	for _, key := range p.keys {
		val, exists := input[key]
		if !exists {
			continue
		}

		code := p.config.Buttons[key]
		pressed := getIntValue(val) == 1

		if was, known := p.buttons[code]; known && was == pressed {
			continue
		}

		p.buttons[code] = pressed
		changes = append(changes, buttonChange{key: code, pressed: pressed})
	}

	return changes
}

// changedAxes are the sticks and triggers that moved since the last state.
func (p *gamepadProcessor) changedAxes(input map[string]any) []inputEvent {
	var events []inputEvent

	set := func(code uint16, value int32) {
		if was, known := p.axes[code]; known && was == value {
			return
		}

		p.axes[code] = value
		events = append(events, inputEvent{Type: evAbs, Code: code, Value: value})
	}

	if s, ok := input[p.config.LeftStick].(map[string]any); ok {
		set(absX, stick(getFloatValue(s["x"])))
		set(absY, stick(getFloatValue(s["y"])))
	}

	if s, ok := input[p.config.RightStick].(map[string]any); ok {
		set(absRX, stick(getFloatValue(s["x"])))
		set(absRY, stick(getFloatValue(s["y"])))
	}

	if v, ok := input[p.config.LeftTrigger]; ok {
		set(absZ, trigger(getFloatValue(v)))
	}

	if v, ok := input[p.config.RightTrigger]; ok {
		set(absRZ, trigger(getFloatValue(v)))
	}

	return events
}

// Helper functions for type conversion.
func getIntValue(val any) int {
	switch v := val.(type) {
	case int:
		return v
	case float64:
		return int(v)
	case float32:
		return int(v)
	default:
		return 0
	}
}

func getFloatValue(val any) float32 {
	switch v := val.(type) {
	case float32:
		return v
	case float64:
		return float32(v)
	case int:
		return float32(v)
	default:
		return 0.0
	}
}
