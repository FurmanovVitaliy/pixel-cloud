package grpcapi

import (
	"math"
	"strings"
	"testing"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	pbStation "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/station"
	pbTasks "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/tasks"
	"github.com/stretchr/testify/assert"
)

// What a hostile or broken station reports reaches Redis and the players' pages bounded: no control
// characters or broken UTF-8, nothing longer than its limit, no impossible numbers.
func TestStationInput_IsBounded(t *testing.T) {
	t.Parallel()

	huge := strings.Repeat("я", 100_000)
	dto := ToRegisterStationRequest(&pb.RegisterRequest{
		GeoData: &pbStation.GeoData{
			City: "Riga\x00\r\nX-Injected: 1" + huge, Country: "\xff\xfeLV",
			Latitude: math.NaN(), Longitude: 500,
		},
		StationLoad: &pbStation.SystemLoad{Cpu: 1e9, Memory: float32(math.Inf(1)), Gpu: -3, Network: float32(math.NaN()), PlayerSlots: 1 << 30},
		Health: &pb.StationHealth{
			Versions: map[string]string{strings.Repeat("k", 100): huge},
			Problems: append(make([]string, 100), huge),
		},
	})

	assert.LessOrEqual(t, len([]rune(dto.City)), maxNameLen)
	assert.NotContains(t, dto.City, "\n")
	assert.NotContains(t, dto.City, "\x00")
	assert.Equal(t, "LV", dto.Country)
	assert.Zero(t, dto.Lat)
	assert.Zero(t, dto.Lon)
	assert.Zero(t, dto.CPULoad)
	assert.Zero(t, dto.RAMLoad)
	assert.Zero(t, dto.GPULoad)
	assert.Zero(t, dto.NetworkLoad)
	assert.Equal(t, uint32(maxSlots), dto.PlayerSlots)
	assert.Len(t, dto.Problems, maxProblems)

	for k, v := range dto.Versions {
		assert.LessOrEqual(t, len(k), 32)
		assert.LessOrEqual(t, len([]rune(v)), maxShortLen)
	}

	games := make([]*pbGame.GameInfo, maxStationGames+10)
	for i := range games {
		games[i] = &pbGame.GameInfo{Name: huge, Folder: huge, Trailers: make([]string, 1000)}
	}

	msg := ToStationMessage(&pb.StationMessage{
		Payload: &pb.StationMessage_StationTaskData{
			StationTaskData: &pbTasks.TaskMessage{
				Payload: &pbTasks.TaskMessage_GamesWithHash{
					GamesWithHash: &pbGame.GamesWithHash{Games: games, GamesHash: huge},
				},
			},
		},
	})
	got := msg.GamesData
	assert.Len(t, got.Games, maxStationGames)
	assert.LessOrEqual(t, len([]rune(got.Games[0].Name)), maxNameLen)
	assert.LessOrEqual(t, len([]rune(got.Games[0].Folder)), maxPathLen)
	assert.Len(t, got.Games[0].Trailers, maxListItems)
	assert.LessOrEqual(t, len([]rune(got.Hash)), maxShortLen)

	// A sane report is kept as it is.
	sane := ToSystemLoad(&pbStation.SystemLoad{Cpu: 40, Memory: 50, Gpu: 60, Network: 120, PlayerSlots: 2})
	assert.InDelta(t, 40, sane.CPU, 1e-6)
	assert.InDelta(t, 120, sane.NET, 1e-6)
	assert.Equal(t, uint32(2), sane.PlayerSlots)
}
