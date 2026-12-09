package grpcapi

import (
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	pbStation "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/station"
	pbTasks "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/tasks"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

// ToRegisterStationRequest converts a register request to a domain request.
func ToRegisterStationRequest(req *pb.RegisterRequest) stations.RegisterRequest {
	return stations.RegisterRequest{
		Timezone:    text(req.GetGeoData().GetTimezone(), maxNameLen),
		Country:     text(req.GetGeoData().GetCountry(), maxNameLen),
		Region:      text(req.GetGeoData().GetRegion(), maxNameLen),
		City:        text(req.GetGeoData().GetCity(), maxNameLen),
		Lat:         within(req.GetGeoData().GetLatitude(), -90, 90),
		Lon:         within(req.GetGeoData().GetLongitude(), -180, 180),
		CPULoad:     percent(req.GetStationLoad().GetCpu()),
		RAMLoad:     percent(req.GetStationLoad().GetMemory()),
		GPULoad:     percent(req.GetStationLoad().GetGpu()),
		NetworkLoad: network(req.GetStationLoad().GetNetwork()),
		PlayerSlots: slots(req.GetStationLoad().GetPlayerSlots()),
		Versions:    versions(req.GetHealth().GetVersions()),
		Problems:    texts(req.GetHealth().GetProblems(), maxProblems, maxProblemLen),
	}
}

// ToSystemLoad converts a system load message to a domain Load.
func ToSystemLoad(req *pbStation.SystemLoad) stations.Load {
	return stations.Load{
		CPU:         percent(req.GetCpu()),
		RAM:         percent(req.GetMemory()),
		GPU:         percent(req.GetGpu()),
		NET:         network(req.GetNetwork()),
		PlayerSlots: slots(req.GetPlayerSlots()),
	}
}

// ToReportedGame converts a protobuf game info to a domain ReportedGame.
func ToReportedGame(req *pbGame.GameInfo) library.ReportedGame {
	return library.ReportedGame{
		ID:          text(req.GetId(), maxShortLen),
		Name:        text(req.GetName(), maxNameLen),
		Folder:      text(req.GetFolder(), maxPathLen),
		URL:         text(req.GetUrl(), maxURLLen),
		Poster:      text(req.GetPosterUrl(), maxURLLen),
		Platform:    text(req.GetPlatform(), maxShortLen),
		Rating:      req.GetRating(),
		Summary:     text(req.GetSummary(), maxURLLen),
		Trailers:    texts(req.GetTrailers(), maxListItems, maxURLLen),
		Screenshots: texts(req.GetScreenshots(), maxListItems, maxURLLen),
		Genres:      texts(req.GetGenres(), maxListItems, maxShortLen),
		ReleaseDate: req.GetReleaseDate(),
		AgeRating:   text(req.GetAgeRating(), maxShortLen),
		Publisher:   text(req.GetPublisher(), maxNameLen),
		Developer:   text(req.GetDeveloper(), maxNameLen),
		SteamAppID:  req.GetSteamAppId(),
	}
}

// ToStationMessage converts protobuf StationMessage to domain StationMessage.
func ToStationMessage(msg *pb.StationMessage) stations.StationMessage {
	out := stations.StationMessage{}

	switch payload := msg.Payload.(type) {
	case *pb.StationMessage_StationTaskData:
		out.MessageType = stations.StationMessageTypeTask
		fillTaskMessage(&out, payload.StationTaskData)

	case *pb.StationMessage_CommandResponse:
		out.MessageType = stations.StationMessageTypeCommandResponse
		out.CommandResponse = toCommandResponse(payload.CommandResponse)
	}

	return out
}

func fillTaskMessage(out *stations.StationMessage, task *pbTasks.TaskMessage) {
	if task == nil {
		return
	}

	switch payload := task.Payload.(type) {
	case *pbTasks.TaskMessage_GamesWithHash:
		out.TaskType = stations.TaskTypeGames
		out.GamesData = &stations.ReportedGames{
			Games: toReportedGames(payload.GamesWithHash.GetGames()),
			Hash:  text(payload.GamesWithHash.GetGamesHash(), maxShortLen),
		}

	case *pbTasks.TaskMessage_StationLoad:
		out.TaskType = stations.TaskTypeLoad
		load := ToSystemLoad(payload.StationLoad)
		out.LoadData = &load

	case *pbTasks.TaskMessage_SessionEnded:
		out.TaskType = stations.TaskTypeSessionEnded
		out.EndedSessionID = text(payload.SessionEnded.GetSessionId(), maxShortLen)
	}
}

func toCommandResponse(resp *pbCommands.CommandResponse) *stations.CommandResponse {
	if resp == nil {
		return nil
	}

	return &stations.CommandResponse{
		ID:            resp.GetTaskId(),
		Status:        stations.CommandStatus(resp.GetStatus().String()),
		ExecutionTime: time.Duration(resp.GetExecutionTimeMs()) * time.Millisecond,
		ErrorMessage:  resp.GetErrorMessage(),
		ErrorCode:     resp.GetErrorCode(),
	}
}

// toReportedGames keeps at most maxStationGames of a station's games.
func toReportedGames(games []*pbGame.GameInfo) []library.ReportedGame {
	if len(games) > maxStationGames {
		games = games[:maxStationGames]
	}

	result := make([]library.ReportedGame, len(games))
	for i, game := range games {
		result[i] = ToReportedGame(game)
	}

	return result
}
