package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/adapters/rtp"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/input/gamepad"
)

// fakePorts hands out empty groups and counts what is out.
type fakePorts struct{ out int }

func (f *fakePorts) Take(context.Context) (*rtp.Group, error) {
	f.out++
	return rtp.NewGroup(rtp.GroupData{}), nil
}

func (f *fakePorts) Give(context.Context, *rtp.Group) error {
	f.out--
	return nil
}

// fakePads makes empty pads or fails, and counts what is out.
type fakePads struct {
	out  int
	fail error
}

func (f *fakePads) Take(context.Context, string, string, string) (*gamepad.Pad, error) {
	if f.fail != nil {
		return nil, f.fail
	}

	f.out++

	return &gamepad.Pad{}, nil
}

func (f *fakePads) Give(*gamepad.Pad) error {
	f.out--
	return nil
}

// A session's player gets ports and a pad; a pad that fails gives the ports back.
func TestResources_TakeAllOrNothing(t *testing.T) {
	t.Parallel()

	ports, pads := &fakePorts{}, &fakePads{}
	res := newResources(ports, pads)

	held, err := res.Take(context.Background(), "alice", "045e", "028e")
	require.NoError(t, err)
	assert.NotNil(t, held.Media)
	assert.NotNil(t, held.Pad)
	assert.Equal(t, 1, ports.out)

	pads.fail = errors.New("no uinput")
	_, err = res.Take(context.Background(), "bob", "", "")
	require.ErrorContains(t, err, "no uinput")
	assert.Equal(t, 1, ports.out, "bob's ports went back")

	_, err = res.Take(context.Background(), "", "", "")
	require.Error(t, err)
}

// Give gives back what a user holds; Close, when the station stops, what anyone still holds.
func TestResources_GiveAndClose(t *testing.T) {
	t.Parallel()

	ports, pads := &fakePorts{}, &fakePads{}
	res := newResources(ports, pads)

	for _, user := range []string{"alice", "bob", "bob"} {
		_, err := res.Take(context.Background(), user, "", "")
		require.NoError(t, err)
	}

	require.NoError(t, res.Give(context.Background(), "alice"))
	assert.Equal(t, 2, ports.out)
	require.NoError(t, res.Give(context.Background(), "nobody"))

	require.NoError(t, res.Close(context.Background()))
	assert.Equal(t, 0, ports.out)
	assert.Equal(t, 0, pads.out)
}
