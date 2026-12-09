package monitoring

import (
	"context"

	"github.com/shirou/gopsutil/v4/mem"
)

// RAMCollector is the r a m collector.
type RAMCollector struct {
	enabled bool
}

// NewRAMCollector creates a r a m collector.
func NewRAMCollector(enabled bool) *RAMCollector {
	return &RAMCollector{enabled: enabled}
}

// Collect returns the RAM usage, in percent.
func (c *RAMCollector) Collect(ctx context.Context) (float32, error) {
	if !c.enabled {
		return 0, nil
	}

	memInfo, err := mem.VirtualMemory()
	if err != nil { //coverage:ignore gopsutil reads /proc, which Linux always has
		return 0, err
	}

	return float32(memInfo.UsedPercent), nil
}

// Name returns the collector's name.
func (c *RAMCollector) Name() string {
	return "ram"
}

// IsEnabled reports whether the collector is enabled.
func (c *RAMCollector) IsEnabled() bool {
	return c.enabled
}
