package monitoring

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tools answers lookPath and output for the vendors' tools it has.
type tools map[string]string

func (t tools) lookPath(name string) (string, error) {
	if _, ok := t[name]; ok {
		return name, nil
	}

	return "", errors.New("not found")
}

func (t tools) output(name string, _ ...string) ([]byte, error) {
	if t[name] == "fail" {
		return nil, errors.New("exit status 1")
	}

	return []byte(t[name]), nil
}

func gpu(gpuType string, have tools, glob string) *GPUCollector {
	return &GPUCollector{enabled: true, gpuType: gpuType, amdBusyGlob: glob, lookPath: have.lookPath, output: have.output}
}

// The load of an NVIDIA card comes from nvidia-smi, of an AMD one without sysfs from rocm-smi; a
// tool that is missing, fails or says no load gives no load.
func TestGPUCollector_VendorsTools(t *testing.T) {
	t.Parallel()

	none := filepath.Join(t.TempDir(), "none*")

	for name, tc := range map[string]struct {
		gpuType string
		have    tools
		load    float32
		err     bool
	}{
		"nvidia":             {gpuType: "nvidia", have: tools{nvidiaSMI: "37\n"}, load: 37},
		"nvidia says none":   {gpuType: "nvidia", have: tools{nvidiaSMI: "[N/A]\n"}},
		"nvidia fails":       {gpuType: "nvidia", have: tools{nvidiaSMI: "fail"}, err: true},
		"no nvidia-smi":      {gpuType: "nvidia", have: tools{}, err: true},
		"amd from rocm-smi":  {gpuType: "amd", have: tools{rocmSMI: "GPU[0]          : GPU use (%): 64\n"}, load: 64},
		"no rocm-smi":        {gpuType: "amd", have: tools{}, err: true},
		"a type it knows no": {gpuType: "intel", have: tools{}, err: true},
	} {
		load, err := gpu(tc.gpuType, tc.have, none).Collect(context.Background())
		if tc.err {
			require.Error(t, err, name)
			continue
		}

		require.NoError(t, err, name)
		assert.InDelta(t, tc.load, load, 1e-6, name)
	}

	off := &GPUCollector{gpuType: "nvidia"}
	load, err := off.Collect(context.Background())
	require.NoError(t, err)
	assert.Zero(t, load)
	assert.False(t, off.IsEnabled())
	assert.Equal(t, "gpu", off.Name())
}

// "auto" is the GPU the PC has: NVIDIA by its tool, AMD by sysfs or its tool, else none.
func TestGPUCollector_Detect(t *testing.T) {
	t.Parallel()

	none := filepath.Join(t.TempDir(), "none*")

	assert.Equal(t, "nvidia", gpu("", tools{nvidiaSMI: ""}, none).detect())
	assert.Equal(t, "amd", gpu("", tools{rocmSMI: ""}, none).detect())
	assert.Empty(t, gpu("", tools{}, none).detect())
	assert.NotNil(t, NewGPUCollector(true, "auto"))
}

// The CPU, the memory and the network are measured from the system; a collector that is off
// measures nothing.
func TestSystemCollectors(t *testing.T) {
	t.Parallel()

	for _, c := range []MetricCollector{NewCPUCollector(true), NewRAMCollector(true), NewNETCollector(true, ""), NewNETCollector(true, "lo"), NewNETCollector(true, "none0")} {
		_, err := c.Collect(context.Background())
		require.NoError(t, err, c.Name())
		assert.True(t, c.IsEnabled())
	}

	for _, c := range []MetricCollector{NewCPUCollector(false), NewRAMCollector(false), NewNETCollector(false, "")} {
		load, err := c.Collect(context.Background())
		require.NoError(t, err)
		assert.Zero(t, load)
		assert.False(t, c.IsEnabled())
		assert.NotEmpty(t, c.Name())
	}
}

// The network's load is what went through it since the last measure, in Mbit/s.
func TestNetworkCollector_Speed(t *testing.T) {
	t.Parallel()

	c := NewNETCollector(true, "lo")
	_, err := c.Collect(context.Background())
	require.NoError(t, err)

	c.lastStats.BytesRecv = 0
	c.lastCollection = c.lastCollection.Add(-1e9)

	speed, err := c.Collect(context.Background())
	require.NoError(t, err)
	assert.Positive(t, speed)
}

// A load file that cannot be read or is no number is passed over; the tools run as programs.
func TestSysfsBusy_AndRun(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "card0", "busy"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "card1"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "card1", "busy"), []byte("?"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "card2"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "card2", "busy"), []byte("40\n"), 0o644))

	busy, ok := sysfsBusy(filepath.Join(dir, "card*", "busy"))
	assert.True(t, ok)
	assert.InDelta(t, float32(40), busy, 1e-6)
	assert.Equal(t, "amd", gpu("", tools{}, filepath.Join(dir, "card*", "busy")).detect())

	out, err := run("echo", "7")
	require.NoError(t, err)
	assert.Equal(t, "7\n", string(out))
}

// The service measures with each collector its config turns on, keeps no more history than it
// says, and averages the station's own metrics too; it stops with its context.
func TestService_MeasuresWithItsCollectors(t *testing.T) {
	t.Parallel()

	m := New(slog.New(slog.DiscardHandler), &Config{
		CollectionInterval: time.Hour, HistorySize: 1,
		EnableCPU: true, EnableRAM: true, EnableNET: true, EnableGPU: true, GPUType: "none",
	})
	m.initializeCollectors()
	assert.Len(t, m.collectors, 4)

	m.AddCustomCollector("player_slots", func() (float32, error) { return 2, nil })
	m.collectMetrics(context.Background())
	m.collectMetrics(context.Background())
	assert.Len(t, m.history, 1)
	assert.InDelta(t, float32(2), m.GetAverageLoad().Custom["player_slots"], 1e-6)

	ctx, cancel := context.WithCancel(context.Background())
	require.NoError(t, m.Start(ctx))
	cancel()
	m.wg.Wait()
}
