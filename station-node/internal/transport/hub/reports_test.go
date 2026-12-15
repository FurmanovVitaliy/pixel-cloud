package hub

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A report longer than its interval does not start a second one beside it, and the wait for the
// station's goroutines covers the last run.
func TestRunEvery_OneRunAtATime(t *testing.T) {
	t.Parallel()

	var running, most, runs atomic.Int32

	report := func(ctx context.Context) {
		n := running.Add(1)
		defer running.Add(-1)

		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}

		runs.Add(1)

		select {
		case <-time.After(30 * time.Millisecond):
		case <-ctx.Done():
		}
	}

	s := &Station{}
	ctx, cancel := context.WithCancel(context.Background())

	s.wg.Add(1)

	go s.runEvery(ctx, 5*time.Millisecond, report)

	assert.Eventually(t, func() bool { return runs.Load() > 2 }, 5*time.Second, 5*time.Millisecond)
	cancel()
	s.wg.Wait()

	assert.Equal(t, int32(1), most.Load())
	assert.Equal(t, int32(0), running.Load(), "no run outlives the wait")
}

type splitLoad struct {
	current monitoring.SystemLoad
	average monitoring.SystemLoad
}

func (s splitLoad) GetCurrentLoad() monitoring.SystemLoad { return s.current }
func (s splitLoad) GetAverageLoad() monitoring.SystemLoad { return s.average }
func (s splitLoad) ResetAndRecalculate(context.Context)   {}

// A station with one slot must report that slot as soon as the session ends. The averaged
// count stays below 1 for the whole history, and the hub would then treat it as none.
func TestReportLoad_PlayerSlotsStayCurrent(t *testing.T) {
	t.Parallel()

	ch := make(chan *link.Task, 1)
	s := &Station{
		services: Services{MonitoringService: splitLoad{
			current: monitoring.SystemLoad{Custom: map[string]float32{monitoring.CustomMetricPlayerSlots: 1}},
			average: monitoring.SystemLoad{CPU: 40, Custom: map[string]float32{monitoring.CustomMetricPlayerSlots: 0.9}},
		}},
		taskSendCh: ch,
	}

	s.reportLoad(context.Background())

	task := <-ch
	load := task.Payload.(*link.StationLoadPayload).Load
	assert.InDelta(t, float32(40), load.CPU, 0.01)
	require.InDelta(t, float32(1), load.Custom[monitoring.CustomMetricPlayerSlots], 1e-6)
}

// The report leaves the monitoring's own map as it is: the command that measures the load reads
// it at the same time.
func TestReportLoad_LeavesTheMonitoringsMap(t *testing.T) {
	t.Parallel()

	average := map[string]float32{monitoring.CustomMetricPlayerSlots: 0.9}
	ch := make(chan *link.Task, 1)
	s := &Station{
		services: Services{MonitoringService: splitLoad{
			current: monitoring.SystemLoad{Custom: map[string]float32{monitoring.CustomMetricPlayerSlots: 1}},
			average: monitoring.SystemLoad{Custom: average},
		}},
		taskSendCh: ch,
	}

	s.reportLoad(context.Background())
	<-ch

	assert.InDelta(t, float32(0.9), average[monitoring.CustomMetricPlayerSlots], 1e-6)
}

// Before its first sample the average has no custom metrics: the free slots still go out.
func TestReportLoad_PlayerSlotsWithoutAnAverageYet(t *testing.T) {
	t.Parallel()

	ch := make(chan *link.Task, 1)
	s := &Station{
		services: Services{MonitoringService: splitLoad{
			current: monitoring.SystemLoad{Custom: map[string]float32{monitoring.CustomMetricPlayerSlots: 1}},
		}},
		taskSendCh: ch,
	}

	s.reportLoad(context.Background())

	task := <-ch
	load := task.Payload.(*link.StationLoadPayload).Load
	require.InDelta(t, float32(1), load.Custom[monitoring.CustomMetricPlayerSlots], 1e-6)
}
