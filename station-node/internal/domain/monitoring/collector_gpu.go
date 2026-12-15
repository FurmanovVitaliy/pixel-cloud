package monitoring

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// GPUCollector measures the load of the station's GPU: from sysfs or rocm-smi for AMD, from
// nvidia-smi for NVIDIA.
type GPUCollector struct {
	enabled bool
	gpuType string
	// amdBusyGlob finds the load files of amdgpu cards; lookPath and output find and run the
	// vendors' tools. Fields, so tests can point them elsewhere.
	amdBusyGlob string
	lookPath    func(file string) (string, error)
	output      func(name string, args ...string) ([]byte, error)
}

// amdBusyGlob: the amdgpu driver reports the load of each card in sysfs, ROCm or not.
const amdBusyGlob = "/sys/class/drm/card*/device/gpu_busy_percent"

// The vendors' tools and the line of their output that carries the load.
const (
	nvidiaSMI = "nvidia-smi"
	rocmSMI   = "/opt/rocm/bin/rocm-smi"
)

var (
	nvidiaLoad = regexp.MustCompile(`(\d+)`)
	rocmLoad   = regexp.MustCompile(`GPU\[\d+\]\s+:\s+GPU use \(%\): (\d+)`)
)

// NewGPUCollector creates a GPU collector; the type "auto" is the GPU this PC has.
func NewGPUCollector(enabled bool, gpuType string) *GPUCollector {
	c := &GPUCollector{enabled: enabled, gpuType: gpuType, amdBusyGlob: amdBusyGlob, lookPath: exec.LookPath, output: run}
	if gpuType == "auto" {
		c.gpuType = c.detect()
	}

	return c
}

// run runs a vendor's tool and gives its output.
func run(name string, args ...string) ([]byte, error) {
	return exec.CommandContext(context.Background(), name, args...).Output() //nolint:gosec // G204: the vendors' tools the station names, not input
}

// Collect returns the GPU usage, in percent.
func (c *GPUCollector) Collect(ctx context.Context) (float32, error) {
	if !c.enabled {
		return 0, nil
	}

	switch c.gpuType {
	case "nvidia":
		return c.GetNvidiaUsage()
	case "amd":
		return c.GetAMDUsage()
	default:
		return 0, fmt.Errorf("unsupported GPU type: %s", c.gpuType)
	}
}

// GetNvidiaUsage returns the NVIDIA GPU usage reported by nvidia-smi.
func (c *GPUCollector) GetNvidiaUsage() (float32, error) {
	return c.tool(nvidiaSMI, nvidiaLoad, "--query-gpu=utilization.gpu", "--format=csv,noheader,nounits")
}

// GetAMDUsage reads the load of the busiest amdgpu card from sysfs, and falls back to
// rocm-smi where sysfs has none (without ROCm the load used to be always 0).
func (c *GPUCollector) GetAMDUsage() (float32, error) {
	if usage, ok := sysfsBusy(c.amdBusyGlob); ok {
		return usage, nil
	}

	return c.tool(rocmSMI, rocmLoad, "--showuse")
}

// tool runs a vendor's tool and reads the load from the first match of load in its output; no
// match is no load.
func (c *GPUCollector) tool(name string, load *regexp.Regexp, args ...string) (float32, error) {
	if _, err := c.lookPath(name); err != nil {
		return 0, fmt.Errorf("%s not available", name)
	}

	out, err := c.output(name, args...)
	if err != nil {
		return 0, err
	}

	matches := load.FindSubmatch(out)
	if len(matches) < 2 {
		return 0, nil
	}

	usage, err := strconv.ParseFloat(string(matches[1]), 32)

	return float32(usage), err
}

// Name returns the collector's name.
func (c *GPUCollector) Name() string {
	return "gpu"
}

// IsEnabled reports whether the collector is enabled.
func (c *GPUCollector) IsEnabled() bool {
	return c.enabled
}

// sysfsBusy returns the highest load among the files matching glob.
func sysfsBusy(glob string) (float32, bool) {
	files, _ := filepath.Glob(glob)

	var busiest float32

	found := false

	for _, f := range files {
		//nolint:gosec // G304: the path is built by the station from its config and its own directories
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}

		v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 32)
		if err != nil {
			continue
		}

		if !found || float32(v) > busiest {
			busiest = float32(v)
		}

		found = true
	}

	return busiest, found
}

// detect is the type of the GPU this PC has, "" when it knows none.
func (c *GPUCollector) detect() string {
	if _, err := c.lookPath(nvidiaSMI); err == nil {
		return "nvidia"
	}

	if _, ok := sysfsBusy(c.amdBusyGlob); ok {
		return "amd"
	}

	if _, err := c.lookPath(rocmSMI); err == nil {
		return "amd"
	}

	return ""
}
