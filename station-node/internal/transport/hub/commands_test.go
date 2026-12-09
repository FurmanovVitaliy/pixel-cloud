package hub

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
)

// blockingLoad measures the load only when its context ends.
type blockingLoad struct{}

func (blockingLoad) GetCurrentLoad() monitoring.SystemLoad   { return monitoring.SystemLoad{} }
func (blockingLoad) GetAverageLoad() monitoring.SystemLoad   { return monitoring.SystemLoad{} }
func (blockingLoad) ResetAndRecalculate(ctx context.Context) { <-ctx.Done() }

// A command that outlives its time is answered TIMED_OUT, not COMPLETED.
func TestRunCommand_OutOfTimeIsTimedOut(t *testing.T) {
	t.Parallel()

	s := &Station{
		log:      slog.New(slog.DiscardHandler),
		services: Services{MonitoringService: blockingLoad{}},
		timeouts: map[link.CommandType]time.Duration{link.CommandTypeRecalculateResources: 10 * time.Millisecond},
	}

	resp := s.runCommand(context.Background(), &link.Command{ID: "c", CommandType: link.CommandTypeRecalculateResources})
	assert.Equal(t, link.CommandStatusTimeout, resp.Status)
	assert.Equal(t, "c", resp.ID)
	assert.Positive(t, resp.ExecutionTime)
}

// A command whose payload does not fit its type fails in the hub's terms before any service runs.
func TestRunCommand_APayloadOfAnotherShapeFails(t *testing.T) {
	t.Parallel()

	s := &Station{log: slog.New(slog.DiscardHandler), timeouts: commandTimeouts()}

	for _, cmd := range []*link.Command{
		{ID: "c1", CommandType: link.CommandTypeCreatePlaySession},
		{ID: "c2", CommandType: link.CommandTypeStopPlaySession, CommandPayload: &link.SessionCommandPayload{}},
		{ID: "c3", CommandType: link.CommandTypePausePlaySession, CommandPayload: &link.CreatePlaySessionPayload{}},
	} {
		resp := s.runCommand(context.Background(), cmd)
		require.Equal(t, link.CommandStatusFailed, resp.Status, cmd.ID)
		assert.Equal(t, errorCodeFailed, resp.ErrorCode, cmd.ID)
		assert.Contains(t, resp.ErrorMessage, "invalid payload", cmd.ID)
	}
}
