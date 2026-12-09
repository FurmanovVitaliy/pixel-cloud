package monitoring

import (
	"context"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/net"
)

// NetworkCollector is the network collector.
type NetworkCollector struct {
	enabled        bool
	interfaceName  string
	lastStats      net.IOCountersStat
	lastCollection time.Time
	mu             sync.RWMutex
}

// NewNETCollector creates a n e t collector.
func NewNETCollector(enabled bool, interfaceName string) *NetworkCollector {
	return &NetworkCollector{
		enabled:       enabled,
		interfaceName: interfaceName,
	}
}

// Collect returns the network usage.
func (c *NetworkCollector) Collect(ctx context.Context) (float32, error) {
	if !c.enabled {
		return 0, nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var (
		stats []net.IOCountersStat
		err   error
	)

	if c.interfaceName != "" {
		stats, err = net.IOCounters(true)
		if err != nil { //coverage:ignore gopsutil reads /proc, which Linux always has
			return 0, err
		}

		// Find specific interface
		for _, stat := range stats {
			if stat.Name == c.interfaceName {
				return c.calculateSpeed(stat), nil
			}
		}

		return 0, nil
	}

	// Get total stats
	stats, err = net.IOCounters(false)
	if err != nil { //coverage:ignore gopsutil reads /proc, which Linux always has
		return 0, err
	}

	if len(stats) == 0 { //coverage:ignore the total of all interfaces is one value
		return 0, nil
	}

	return c.calculateSpeed(stats[0]), nil
}

func (c *NetworkCollector) calculateSpeed(current net.IOCountersStat) float32 {
	now := time.Now()

	if c.lastCollection.IsZero() {
		c.lastStats = current
		c.lastCollection = now

		return 0
	}

	timeDiff := now.Sub(c.lastCollection).Seconds()
	if timeDiff == 0 { //coverage:ignore two measures a clock tick apart
		return 0
	}

	bytesDiff := float64(current.BytesSent + current.BytesRecv - c.lastStats.BytesSent - c.lastStats.BytesRecv)
	speed := bytesDiff / timeDiff // bytes per second

	c.lastStats = current
	c.lastCollection = now

	// Convert to Mbps
	return float32(speed * 8 / 1024 / 1024)
}

// Name returns the collector's name.
func (c *NetworkCollector) Name() string {
	return "network"
}

// IsEnabled reports whether the collector is enabled.
func (c *NetworkCollector) IsEnabled() bool {
	return c.enabled
}
