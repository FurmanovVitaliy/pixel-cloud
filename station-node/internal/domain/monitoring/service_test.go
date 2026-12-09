package monitoring

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCollector is a MetricCollector returning a fixed value, used to drive collectMetrics
// without touching real hardware.
type fakeCollector struct {
	name    string
	value   float32
	enabled bool
	calls   atomic.Int32
}

func (f *fakeCollector) Collect(_ context.Context) (float32, error) {
	f.calls.Add(1)
	return f.value, nil
}
func (f *fakeCollector) Name() string    { return f.name }
func (f *fakeCollector) IsEnabled() bool { return f.enabled }

func newTestService() *Service {
	return New(slog.New(slog.DiscardHandler), &Config{
		CollectionInterval: 10 * time.Millisecond,
		HistorySize:        10,
	})
}

// historyLen reads the history's length under the service's lock: the loop writes it on every tick.
func historyLen(m *Service) int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return len(m.history)
}

// collectMetrics maps each collector onto the right field of SystemLoad: cpu/ram/net/gpu on the
// main fields, everything else into Custom.
func TestCollectMetrics_MapsCollectors(t *testing.T) {
	t.Parallel()

	m := newTestService()
	m.collectors = map[string]MetricCollector{
		"cpu":  &fakeCollector{name: "cpu", value: 1.5, enabled: true},
		"ram":  &fakeCollector{name: "ram", value: 2.5, enabled: true},
		"net":  &fakeCollector{name: "net", value: 3.5, enabled: true},
		"gpu":  &fakeCollector{name: "gpu", value: 4.5, enabled: true},
		"temp": &fakeCollector{name: "temp", value: 42, enabled: true},
	}

	m.collectMetrics(context.Background())

	load := m.GetCurrentLoad()
	assert.InDelta(t, float32(1.5), load.CPU, 1e-6)
	assert.InDelta(t, float32(2.5), load.RAM, 1e-6)
	assert.InDelta(t, float32(3.5), load.NET, 1e-6)
	assert.InDelta(t, float32(4.5), load.GPU, 1e-6)
	assert.InDelta(t, float32(42), load.Custom["temp"], 1e-6)
}

// A disabled collector is skipped and never called.
func TestCollectMetrics_SkipsDisabled(t *testing.T) {
	t.Parallel()

	m := newTestService()
	disabled := &fakeCollector{name: "cpu", value: 99, enabled: false}
	m.collectors = map[string]MetricCollector{"cpu": disabled}

	m.collectMetrics(context.Background())

	assert.InDelta(t, float32(0), m.GetCurrentLoad().CPU, 1e-6, "disabled collector contributes nothing")
	assert.Equal(t, int32(0), disabled.calls.Load())
}

// An erroring collector is logged and skipped, leaving the load untouched.
func TestCollectMetrics_SkipsErroring(t *testing.T) {
	t.Parallel()

	m := newTestService()
	erring := &errorCollector{name: "cpu"}
	m.collectors = map[string]MetricCollector{"cpu": erring}

	m.collectMetrics(context.Background())

	assert.InDelta(t, float32(0), m.GetCurrentLoad().CPU, 1e-6)
	assert.Equal(t, int32(1), erring.calls.Load())
}

// Start begins the loop and Stop ends it; a second Start is rejected.
func TestStartStop(t *testing.T) {
	t.Parallel()

	m := newTestService()
	m.collectors = map[string]MetricCollector{"cpu": &fakeCollector{name: "cpu", value: 1}}

	require.NoError(t, m.Start(context.Background()))
	assert.True(t, m.running)

	require.ErrorIs(t, m.Start(context.Background()), ErrServiceAlreadyRunning)

	m.Stop()
	assert.False(t, m.running)

	// Stop is idempotent: a second call returns nil.
	require.NoError(t, m.Stop())
}

// While running, the loop collects a sample on every tick and stores it in the history.
func TestMonitorLoop_CollectsOnTick(t *testing.T) {
	t.Parallel()

	m := newTestService()
	counter := &fakeCollector{name: "cpu", value: 7, enabled: true}
	m.collectors = map[string]MetricCollector{"cpu": counter}

	require.NoError(t, m.Start(context.Background()))
	defer m.Stop()

	require.Eventually(t, func() bool {
		return historyLen(m) > 0
	}, 2*time.Second, 5*time.Millisecond)

	assert.Positive(t, historyLen(m))
	assert.Positive(t, counter.calls.Load())
}

// GetCurrentLoad and GetAverageLoad read the state without mutating it.
func TestGetCurrentAndAverageLoad(t *testing.T) {
	t.Parallel()

	m := newTestService()
	m.collectors = map[string]MetricCollector{"cpu": &fakeCollector{name: "cpu", value: 3, enabled: true}}

	require.NoError(t, m.Start(context.Background()))
	defer m.Stop()

	require.Eventually(t, func() bool {
		return historyLen(m) > 0
	}, 2*time.Second, 5*time.Millisecond)

	// Stopped, so that no tick adds a sample between the reads and the check.
	require.NoError(t, m.Stop())

	before := historyLen(m)

	current := m.GetCurrentLoad()
	assert.InDelta(t, float32(3), current.CPU, 1e-6)

	avg := m.GetAverageLoad()
	assert.InDelta(t, float32(3), avg.CPU, 1e-6)
	assert.Equal(t, before, historyLen(m), "reads do not add history")
}

// With an empty history the average is a zero load (timestamp and an empty custom map are set).
func TestGetAverageLoad_EmptyHistory(t *testing.T) {
	t.Parallel()

	m := newTestService()
	avg := m.GetAverageLoad()
	assert.Zero(t, avg.CPU)
	assert.Zero(t, avg.RAM)
	assert.Zero(t, avg.NET)
	assert.Zero(t, avg.GPU)
	assert.Empty(t, avg.Custom)
}

// Reset clears both the current load and the history.
func TestReset(t *testing.T) {
	t.Parallel()

	m := newTestService()
	m.collectors = map[string]MetricCollector{"cpu": &fakeCollector{name: "cpu", value: 3, enabled: true}}

	require.NoError(t, m.Start(context.Background()))
	defer m.Stop()

	require.Eventually(t, func() bool {
		return historyLen(m) > 0
	}, 2*time.Second, 5*time.Millisecond)

	// Stopped, so that no tick refills the history after the reset.
	require.NoError(t, m.Stop())

	m.Reset()

	current := m.GetCurrentLoad()
	assert.Zero(t, current.CPU)
	assert.Zero(t, current.RAM)
	assert.Zero(t, current.NET)
	assert.Zero(t, current.GPU)
	assert.Empty(t, current.Custom)
	assert.Zero(t, historyLen(m))
}

// ResetAndRecalculate resets the history and immediately takes one sample.
func TestResetAndRecalculate(t *testing.T) {
	t.Parallel()

	m := newTestService()
	m.history = append(m.history, SystemLoad{CPU: 1})
	m.collectors = map[string]MetricCollector{"cpu": &fakeCollector{name: "cpu", value: 8, enabled: true}}

	m.ResetAndRecalculate(context.Background())

	assert.Len(t, m.history, 1, "reset clears the history, then one sample is taken")
	assert.InDelta(t, float32(8), m.GetCurrentLoad().CPU, 1e-6, "then one sample is taken")
}

// AddCustomCollector registers a named custom collector that shows up in the collected load.
func TestAddCustomCollector(t *testing.T) {
	t.Parallel()

	m := newTestService()
	m.AddCustomCollector("free_slots", func() (float32, error) { return 3, nil })

	require.Contains(t, m.collectors, "free_slots")

	m.collectMetrics(context.Background())
	assert.InDelta(t, float32(3), m.GetCurrentLoad().Custom["free_slots"], 1e-6)
}

// errorCollector is a MetricCollector that always fails.
type errorCollector struct {
	name  string
	calls atomic.Int32
}

func (e *errorCollector) Collect(_ context.Context) (float32, error) {
	e.calls.Add(1)
	return 0, context.Canceled
}
func (e *errorCollector) Name() string    { return e.name }
func (e *errorCollector) IsEnabled() bool { return true }
