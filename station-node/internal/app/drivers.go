package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/input/gamepad"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/input/steamproxy"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/media/software"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/media/vaapi"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/sandbox/docker"
)

// The drivers the station runs sessions with, one registry per axis (style p. 9): a new platform
// (Windows, NVIDIA) adds its variant here and the owner names it in session.drivers.

// sandboxDriver isolates a session: it runs the session's container.
type sandboxDriver interface {
	sessions.ContainerRunner
	Probe(ctx context.Context) error
}

// mediaDriver is the GPU the session image encodes on: the device nodes the session gets.
type mediaDriver struct {
	// cardNode is the primary node beside the render node.
	cardNode func(renderNode string) (string, error)
	probe    func(renderNode string) error
}

// inputDriver gives a session the player's pads.
type inputDriver struct {
	probe func() error
	// steam gives a steam session a uinput of its own.
	steam func() sessions.SteamInput
}

// uinputPath is the device the station makes its virtual pads through.
const uinputPath = "/dev/uinput"

// probeTimeout bounds a driver's check.
const probeTimeout = 5 * time.Second

func sandboxDrivers() map[string]func() sandboxDriver {
	return map[string]func() sandboxDriver{
		"docker": func() sandboxDriver { return docker.NewRunner() },
	}
}

func mediaDrivers() map[string]mediaDriver {
	return map[string]mediaDriver{
		"software": {cardNode: software.PrimaryNodeFor, probe: software.Probe},
		"vaapi":    {cardNode: vaapi.PrimaryNodeFor, probe: vaapi.Probe},
	}
}

func inputDrivers() map[string]inputDriver {
	return map[string]inputDriver{
		"uinput": {
			probe: func() error { return gamepad.Probe(uinputPath) },
			steam: func() sessions.SteamInput { return steamproxy.Driver{} },
		},
	}
}

// pick is the driver the config names for an axis; an unknown name is an error that lists the
// known ones.
func pick[T any](axis, name string, known map[string]T) (T, error) {
	d, ok := known[name]
	if !ok {
		names := make([]string, 0, len(known))
		for n := range known {
			names = append(names, n)
		}

		slices.Sort(names)

		return d, fmt.Errorf("session.drivers.%s: unknown driver %q (known: %s)", axis, name, strings.Join(names, ", "))
	}

	return d, nil
}

// drivers are the drivers the config names.
type drivers struct {
	sandbox sandboxDriver
	media   mediaDriver
	input   inputDriver
}

func pickDrivers(cfg config.Config) (drivers, error) {
	names := cfg.Session.Drivers

	sandbox, err := pick("sandbox", names.Sandbox, sandboxDrivers())
	if err != nil {
		return drivers{}, err
	}

	media, err := pick("media", names.Media, mediaDrivers())
	if err != nil {
		return drivers{}, err
	}

	input, err := pick("input", names.Input, inputDrivers())
	if err != nil {
		return drivers{}, err
	}

	return drivers{sandbox: sandbox(), media: media, input: input}, nil
}

// probes are the drivers' checks the sessions' Health runs: what is not ready reaches the owner's
// panel instead of stopping the station.
func (d drivers) probes(cfg config.Config) []sessions.Probe {
	names := cfg.Session.Drivers

	return []sessions.Probe{
		{Name: "sandbox " + names.Sandbox, Check: func() error {
			ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
			defer cancel()

			return d.sandbox.Probe(ctx)
		}},
		{Name: "media " + names.Media, Check: func() error { return d.media.probe(cfg.Session.RenderNode) }},
		{Name: "input " + names.Input, Check: d.input.probe},
	}
}
