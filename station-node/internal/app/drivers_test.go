package app

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/config"
)

// The config names one driver per axis; the station knows docker, uinput and vaapi, and an unknown
// name is refused with the known ones.
func TestPickDrivers(t *testing.T) {
	t.Parallel()

	d, err := pickDrivers(config.Default())
	require.NoError(t, err)
	assert.NotNil(t, d.sandbox)
	assert.NotNil(t, d.input.steam())

	softCfg := config.Default()
	softCfg.Session.Drivers.Media = "software"
	soft, err := pickDrivers(softCfg)
	require.NoError(t, err)
	card, err := soft.media.cardNode("/dev/dri/renderD999")
	require.NoError(t, err)
	assert.Empty(t, card)
	require.NoError(t, soft.media.probe("/dev/dri/renderD999"))

	for axis, change := range map[string]func(*config.Config){
		"sandbox": func(c *config.Config) { c.Session.Drivers.Sandbox = "hyper-v" },
		"media":   func(c *config.Config) { c.Session.Drivers.Media = "nvenc" },
		"input":   func(c *config.Config) { c.Session.Drivers.Input = "vigem" },
	} {
		cfg := config.Default()
		change(&cfg)

		_, err := pickDrivers(cfg)
		require.ErrorContains(t, err, "session.drivers."+axis, axis)
		assert.ErrorContains(t, err, "known:", axis)
	}
}

// Each driver's check is named by its axis and driver, so the owner sees which part is not ready.
func TestDrivers_Probes(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.Session.RenderNode = "/dev/dri/renderD999"

	d, err := pickDrivers(cfg)
	require.NoError(t, err)

	d.input.probe = func() error { return errors.New("no uinput") }

	got := map[string]error{}
	for _, p := range d.probes(cfg) {
		got[p.Name] = p.Check()
	}

	assert.Len(t, got, 3)
	assert.Contains(t, got, "sandbox docker")
	require.Error(t, got["media vaapi"], "no such render node")
	assert.EqualError(t, got["input uinput"], "no uinput")
}
