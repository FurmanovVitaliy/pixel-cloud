package gamepad

import (
	"bytes"
	"context"
	"encoding/binary"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func processorOnFile(t *testing.T) (*gamepadProcessor, func() []inputEvent) {
	t.Helper()

	file, err := os.Create(filepath.Join(t.TempDir(), "events"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })

	config, err := ConvertExternalConfig(ExternalControllerConfig{
		Buttons: map[string]string{"btn0": "ButtonSouth", "btn1": "ButtonEast", "btn12": "ButtonDpadUp"},
	})
	require.NoError(t, err)

	config.LeftStick, config.RightStick, config.LeftTrigger, config.RightTrigger = "axes0", "axes1", "btn6", "btn7"

	p := NewGamepadProcessor(slog.New(slog.DiscardHandler), &Xbox360{file: file, ff: newFeedback()}, config)

	read := func() []inputEvent {
		data, err := os.ReadFile(file.Name())
		require.NoError(t, err)

		events := make([]inputEvent, len(data)/inputEventSize)
		require.NoError(t, binary.Read(bytes.NewReader(data), binary.LittleEndian, events))

		return events
	}

	return p, read
}

func reports(events []inputEvent) int {
	n := 0

	for _, ev := range events {
		if ev.Type == evSyn {
			n++
		}
	}

	return n
}

// One state of the pad reaches the game in one report.
func TestGamepadProcessor_OneStateOneReport(t *testing.T) {
	t.Parallel()

	p, read := processorOnFile(t)
	p.ProcessInput(context.Background(), []byte(`{"seq":1,"btn0":1,"btn1":1,"btn12":1,"btn6":0.5,"btn7":0,"axes0":{"x":1,"y":0},"axes1":{"x":0,"y":-1}}`))

	events := read()
	assert.Equal(t, 1, reports(events))
	assert.Equal(t, evSyn, int(events[len(events)-1].Type))

	// The same state again moves nothing.
	p.ProcessInput(context.Background(), []byte(`{"seq":2,"btn0":1,"btn1":1,"btn12":1,"btn6":0.5,"btn7":0,"axes0":{"x":1,"y":0},"axes1":{"x":0,"y":-1}}`))
	assert.Len(t, read(), len(events))
}

// A state older than the last one came late on the unordered channel: it is dropped.
func TestGamepadProcessor_DropsOlderStates(t *testing.T) {
	t.Parallel()

	p, read := processorOnFile(t)
	p.ProcessInput(context.Background(), []byte(`{"seq":5,"btn0":0}`))
	p.ProcessInput(context.Background(), []byte(`{"seq":4,"btn0":1}`))

	for _, ev := range read() {
		assert.False(t, ev.Type == evKey && ev.Value == 1, "the late press must not reach the game")
	}

	// A new pad channel is a new page, numbering from its start.
	p.Feedback(nil)
	p.ProcessInput(context.Background(), []byte(`{"seq":1,"btn0":1}`))

	pressed := false
	for _, ev := range read() {
		pressed = pressed || (ev.Type == evKey && ev.Value == 1)
	}

	assert.True(t, pressed)
}
