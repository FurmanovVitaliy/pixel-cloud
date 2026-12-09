package gamepad

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The pad's left face button reaches games as X (BTN_X, 0x133) and the top one as Y (BTN_Y,
// 0x134), from the browser's name through the layout and the Xbox 360 pad.
func TestXbox360_FaceButtonsAsXpadHasThem(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]uint16{"ButtonWest": btnX, "ButtonNorth": btnY} {
		file, err := os.Create(filepath.Join(t.TempDir(), "events"))
		require.NoError(t, err)

		pad := &Xbox360{file: file, ff: newFeedback()}
		require.NoError(t, pad.ButtonDown(buttonNameToCode[name]))
		require.NoError(t, file.Close())

		data, err := os.ReadFile(file.Name())
		require.NoError(t, err)

		var ev inputEvent
		require.NoError(t, binary.Read(bytes.NewReader(data), binary.LittleEndian, &ev))
		assert.Equal(t, want, ev.Code, name)
	}
}

// A uinput the station cannot open fails the check.
func TestProbe_AUinputTheStationCannotOpen(t *testing.T) {
	t.Parallel()

	require.ErrorContains(t, Probe(filepath.Join(t.TempDir(), "uinput")), "open")
}
