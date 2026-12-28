package gamepad

import (
	"encoding/json"
	"io/fs"
	"testing"

	resources "github.com/FurmanovVitaliy/pixel-cloud/station-node/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The browser sends every pad in the Standard Gamepad layout (frontend/src/shared/pad/gamepad.ts):
// face buttons btn0–btn3, triggers btn6/btn7, sticks axes0/axes1. Every shipped configuration
// reads those names, or the pad's buttons go nowhere.
func TestShippedConfigs_ReadWhatTheBrowserSends(t *testing.T) {
	t.Parallel()

	files, err := fs.Glob(resources.Resources, "inputs/controllers/*.json")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	for _, f := range files {
		data, err := fs.ReadFile(resources.Resources, f)
		require.NoError(t, err)

		var ext ExternalControllerConfig
		require.NoError(t, json.Unmarshal(data, &ext), f)
		cfg, err := ConvertExternalConfig(ext)
		require.NoError(t, err, f)

		assert.Equal(t, "btn6", cfg.LeftTrigger, f)
		assert.Equal(t, "btn7", cfg.RightTrigger, f)
		assert.Equal(t, "axes0", cfg.LeftStick, f)
		assert.Equal(t, "axes1", cfg.RightStick, f)
		// X on the left and Y on top, as Linux and Wine read them.
		assert.Equal(t, 0x133, cfg.Buttons["btn2"], "%s: the left face button is BTN_X", f)
		assert.Equal(t, 0x134, cfg.Buttons["btn3"], "%s: the top face button is BTN_Y", f)
		assert.Equal(t, 0x130, cfg.Buttons["btn0"], f)
		assert.Equal(t, 0x131, cfg.Buttons["btn1"], f)
	}
}
