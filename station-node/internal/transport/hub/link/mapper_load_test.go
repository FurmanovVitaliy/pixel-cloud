package link

import (
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/stretchr/testify/assert"
)

// The load report carries the free player slots.
func TestMapTask_LoadCarriesThePlayerSlots(t *testing.T) {
	t.Parallel()

	msg := mapTaskToProto(&Task{
		Type: TaskTypeStationLoad,
		Payload: &StationLoadPayload{
			Load: monitoring.SystemLoad{CPU: 10, Custom: map[string]float32{monitoring.CustomMetricPlayerSlots: 2}},
		},
	})
	load := msg.GetStationLoad()
	assert.Equal(t, uint32(2), load.GetPlayerSlots())
}
