package monitoring

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The load of an AMD card comes from sysfs, without ROCm; with two cards, the busier one
// counts.
func TestGPUCollector_AMDLoadFromSysfs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for card, load := range map[string]string{"card0": "12\n", "card1": "57\n"} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, card, "device"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, card, "device", "gpu_busy_percent"), []byte(load), 0o644))
	}

	c := &GPUCollector{enabled: true, gpuType: "amd", amdBusyGlob: filepath.Join(dir, "card*", "device", "gpu_busy_percent")}

	load, err := c.Collect(context.Background())

	require.NoError(t, err)
	assert.InDelta(t, float32(57), load, 1e-6)
}
