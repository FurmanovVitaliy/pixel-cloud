package gamepad

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestPads(t *testing.T) *Pads {
	t.Helper()

	return NewPads(slog.New(slog.DiscardHandler), filepath.Join(t.TempDir(), "uinput"))
}

// A pad the browser has not shown yet comes without ids and gets the built-in layout: it must
// read the triggers and face buttons the way the browser sends them.
func TestDefaultLayout_ReadsWhatTheBrowserSends(t *testing.T) {
	t.Parallel()

	cfg, err := ConvertExternalConfig(newTestPads(t).layout("", ""))
	require.NoError(t, err)

	assert.Equal(t, "btn6", cfg.LeftTrigger)
	assert.Equal(t, "btn7", cfg.RightTrigger)
	assert.Equal(t, 0x133, cfg.Buttons["btn2"], "the left face button is BTN_X")
	assert.Equal(t, 0x134, cfg.Buttons["btn3"], "the top face button is BTN_Y")
}

// The pads the repository describes are known by vendor and product; a pad of a known vendor and
// another product takes the vendor's default, any other pad the built-in layout.
func TestPads_Layouts(t *testing.T) {
	t.Parallel()

	pads := newTestPads(t)
	require.NoError(t, pads.Load("../../../../config/inputs/controllers"))

	assert.Equal(t, "Sony DualSense Controller", pads.layout("054c", "0ce6").Name)
	assert.Len(t, pads.layouts, 4)

	pads.layouts["054c:default"] = pads.layouts["054c:0ce6"]
	assert.Equal(t, "Sony DualSense Controller", pads.layout("054c", "ffff").Name, "the vendor's default")
	assert.Equal(t, "Default Controller", pads.layout("dead", "beef").Name)
}

// Without layouts the station still runs, every pad on the built-in one; a layout that is not
// JSON is passed over.
func TestPads_LoadIsOptional(t *testing.T) {
	t.Parallel()

	pads := newTestPads(t)
	require.NoError(t, pads.Load(filepath.Join(t.TempDir(), "none")))
	assert.Empty(t, pads.layouts)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0o600))
	require.NoError(t, pads.Load(dir))
	assert.Empty(t, pads.layouts)
}

// A pad needs the station's uinput; one the pool did not make is not given back.
func TestPads_TakeAndGive(t *testing.T) {
	t.Parallel()

	pads := newTestPads(t)

	_, err := pads.Take(context.Background(), "alice", "045e", "028e")
	require.ErrorContains(t, err, "gamepad of alice")

	require.Error(t, pads.Give(&Pad{}))
}

// The event node of a device is found by the name sysfs gives, without opening any device.
func TestFindEvdevPath_BySysfsName(t *testing.T) {
	t.Parallel()

	sys, dev := t.TempDir(), t.TempDir()
	for event, name := range map[string]string{"event3": "Power Button", "event21": "virtual-gamepad-user_2"} {
		dir := filepath.Join(sys, event, "device")
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "name"), []byte(name+"\n"), 0o644))
	}

	require.NoError(t, os.WriteFile(filepath.Join(dev, "event21"), nil, 0o600))

	path, err := findEvdevPathIn(sys, dev, "virtual-gamepad-user_2")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dev, "event21"), path)

	_, err = findEvdevPathIn(sys, dev, "virtual-gamepad-user_9")
	assert.ErrorIs(t, err, ErrDeviceNotFound)
}
