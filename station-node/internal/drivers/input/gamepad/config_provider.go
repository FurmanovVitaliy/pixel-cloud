package gamepad

import (
	"fmt"

	"github.com/FurmanovVitaliy/uinput"
)

// ConvertExternalConfig converts an external controller configuration to an internal controller configuration.
func ConvertExternalConfig(extConfig ExternalControllerConfig) (ControllerConfig, error) {
	// Convert string button names to uinput constants
	buttons := make(map[string]int)

	for jsonKey, buttonName := range extConfig.Buttons {
		if buttonCode, exists := buttonNameToCode[buttonName]; exists {
			buttons[jsonKey] = buttonCode
		} else {
			return ControllerConfig{}, fmt.Errorf("unknown button name: %s", buttonName)
		}
	}

	return ControllerConfig{
		Name:         extConfig.Name,
		Vendor:       extConfig.Vendor,
		Product:      extConfig.Product,
		Buttons:      buttons,
		LeftStick:    extConfig.Sticks.Left,
		RightStick:   extConfig.Sticks.Right,
		LeftTrigger:  extConfig.Triggers.Left,
		RightTrigger: extConfig.Triggers.Right,
	}, nil
}

// Button name to uinput code mapping. The names are positions in the browser's Standard
// Gamepad layout: West is the left face button, North the top one. Linux and Wine read the
// face buttons by their Xbox labels: X, on the left, is BTN_X (0x133) and Y, on top, is BTN_Y
// (0x134). The library names those codes after BTN_NORTH and BTN_WEST, the aliases Linux gives
// them, so West takes uinput.ButtonNorth and North takes uinput.ButtonWest; the plain mapping
// swapped X and Y in games.
//
//nolint:gochecknoglobals // a constant lookup table
var buttonNameToCode = map[string]int{
	"ButtonSouth":       uinput.ButtonSouth,
	"ButtonEast":        uinput.ButtonEast,
	"ButtonWest":        uinput.ButtonNorth, // 0x133, BTN_X
	"ButtonNorth":       uinput.ButtonWest,  // 0x134, BTN_Y
	"ButtonBumperLeft":  uinput.ButtonBumperLeft,
	"ButtonBumperRight": uinput.ButtonBumperRight,
	"ButtonSelect":      uinput.ButtonSelect,
	"ButtonStart":       uinput.ButtonStart,
	"ButtonThumbLeft":   uinput.ButtonThumbLeft,
	"ButtonThumbRight":  uinput.ButtonThumbRight,
	"ButtonDpadUp":      uinput.ButtonDpadUp,
	"ButtonDpadDown":    uinput.ButtonDpadDown,
	"ButtonDpadLeft":    uinput.ButtonDpadLeft,
	"ButtonDpadRight":   uinput.ButtonDpadRight,
	"ButtonMode":        uinput.ButtonMode,
}
