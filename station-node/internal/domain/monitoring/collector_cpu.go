package monitoring

import (
	"context"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
)

// CPUCollector is the c p u collector.
type CPUCollector struct {
	enabled bool
}

// NewCPUCollector creates a c p u collector.
func NewCPUCollector(enabled bool) *CPUCollector {
	return &CPUCollector{enabled: enabled}
}

// Collect returns the CPU usage, in percent.
func (c *CPUCollector) Collect(ctx context.Context) (float32, error) {
	if !c.enabled {
		return 0, nil
	}

	percentages, err := cpu.Percent(time.Second, false)
	if err != nil { //coverage:ignore gopsutil reads /proc, which Linux always has
		return 0, err
	}

	if len(percentages) == 0 { //coverage:ignore the total of all CPUs is one value
		return 0, nil
	}

	return float32(percentages[0]), nil
}

// Name returns the collector's name.
func (c *CPUCollector) Name() string {
	return "cpu"
}

// IsEnabled reports whether the collector is enabled.
func (c *CPUCollector) IsEnabled() bool {
	return c.enabled
}
