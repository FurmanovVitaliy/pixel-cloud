package link

import (
	"time"

	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbResource "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands/resource"
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	pbStation "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/station"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	pbTasks "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/tasks"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
)

//	╭────────────────────────────╮
//	│      Task Mappers          │
//	╰────────────────────────────╯

// mapTaskToProto converts domain task to protobuf task message.
func mapTaskToProto(domainTask *Task) *pbTasks.TaskMessage {
	if domainTask == nil {
		return nil
	}

	msg := &pbTasks.TaskMessage{}

	switch payload := domainTask.Payload.(type) {
	case *StationLoadPayload:
		msg.Payload = &pbTasks.TaskMessage_StationLoad{
			StationLoad: &pbStation.SystemLoad{
				Cpu:         payload.Load.CPU,
				Memory:      payload.Load.RAM,
				Gpu:         payload.Load.GPU,
				Network:     payload.Load.NET,
				PlayerSlots: uint32(payload.Load.Custom[monitoring.CustomMetricPlayerSlots]),
			},
		}

	case *SessionEndedPayload:
		msg.Payload = &pbTasks.TaskMessage_SessionEnded{
			SessionEnded: &pbTasks.SessionEnded{SessionId: payload.SessionID},
		}

	case *GamesWithHashPayload:
		msg.Payload = &pbTasks.TaskMessage_GamesWithHash{
			GamesWithHash: &pbGame.GamesWithHash{
				Games:     mapGamesToProto(payload),
				GamesHash: payload.Hash,
			},
		}
	}

	return msg
}

func mapGamesToProto(games *GamesWithHashPayload) []*pbGame.GameInfo {
	pbGames := make([]*pbGame.GameInfo, len(games.Games))
	for i := range games.Games {
		game := &games.Games[i]
		pbGames[i] = &pbGame.GameInfo{
			Id:          game.ID,
			Name:        game.Name,
			Folder:      game.Folder,
			Url:         game.URL,
			PosterUrl:   game.Poster,
			Platform:    game.Platform,
			Rating:      game.Rating,
			Summary:     game.Summary,
			Trailers:    game.Trailers,
			Screenshots: game.Screenshots,
			Genres:      game.Genres,
			ReleaseDate: game.ReleaseDate,
			AgeRating:   game.AgeRating,
			Publisher:   game.Publisher,
			Developer:   game.Developer,
			SteamAppId:  game.SteamAppID,
		}
	}

	return pbGames
}

//	╭────────────────────────────╮
//	│    Command Mappers         │
//	╰────────────────────────────╯

// mapCommandFromProto converts protobuf command to domain command.
func mapCommandFromProto(pbCmd *pbCommands.CommandMessage) *Command {
	if pbCmd == nil {
		return nil
	}

	cmd := &Command{
		ID: pbCmd.TaskId,
	}

	switch payload := pbCmd.Command.(type) {
	case *pbCommands.CommandMessage_RecalculateResources:
		cmd.CommandType = CommandTypeRecalculateResources

	case *pbCommands.CommandMessage_CreatePlaySession:
		cmd.CommandType = CommandTypeCreatePlaySession

		if payload.CreatePlaySession != nil {
			createSession := payload.CreatePlaySession

			// Extract platform and input type from PlayerEnv
			platform := ""
			inputType := ""
			inputVendor := ""
			inputProduct := ""

			var displayWidth, displayHeight uint32

			if env := createSession.PlayerEnv; env != nil {
				platform = env.Platform.String()
				inputType = env.InputType.String()
				inputVendor = env.InputVendor
				inputProduct = env.InputProduct
				//nolint:gosec // G115: the display size is carried, the station does not use it
				displayWidth = uint32(env.DisplayWidth)
				//nolint:gosec // G115: the display size is carried, the station does not use it
				displayHeight = uint32(env.DisplayHeight)
			}

			cmd.CommandPayload = &CreatePlaySessionPayload{
				SessionID:     createSession.SessionId,
				Username:      createSession.Username,
				GameID:        createSession.GameId,
				GameName:      createSession.GameName,
				Platform:      platform,
				InputType:     inputType,
				InputVendor:   inputVendor,
				InputProduct:  inputProduct,
				DisplayWidth:  displayWidth,
				DisplayHeight: displayHeight,
			}
		}

	case *pbCommands.CommandMessage_StartPlaySession:
		cmd.CommandType = CommandTypeStartPlaySession
		cmd.CommandPayload = &SessionCommandPayload{SessionID: payload.StartPlaySession.GetSessionId()}

	case *pbCommands.CommandMessage_PausePlaySession:
		cmd.CommandType = CommandTypePausePlaySession
		cmd.CommandPayload = &SessionCommandPayload{SessionID: payload.PausePlaySession.GetSessionId()}

	case *pbCommands.CommandMessage_StopPlaySession:
		cmd.CommandType = CommandTypeStopPlaySession
		cmd.CommandPayload = &SessionCommandPayload{SessionID: payload.StopPlaySession.GetSessionId()}
	}

	return cmd
}

// mapCommandResponseToProto converts domain command response to protobuf.
func mapCommandResponseToProto(domainResp *CommandResponse) *pbCommands.CommandResponse {
	if domainResp == nil {
		return nil
	}

	pbResp := &pbCommands.CommandResponse{
		TaskId:          domainResp.ID,
		ErrorCode:       domainResp.ErrorCode,
		ErrorMessage:    domainResp.ErrorMessage,
		ExecutionTimeMs: int64(domainResp.ExecutionTime / time.Millisecond),
	}

	// Map status
	switch domainResp.Status {
	case CommandStatusPending:
		pbResp.Status = pbCommands.CommandStatus_COMMAND_STATUS_PENDING
	case CommandStatusCompleted:
		pbResp.Status = pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED
	case CommandStatusFailed:
		pbResp.Status = pbCommands.CommandStatus_COMMAND_STATUS_FAILED
	case CommandStatusTimeout:
		pbResp.Status = pbCommands.CommandStatus_COMMAND_STATUS_TIMED_OUT
	}

	// Only the resource command answers with a payload: the station's load.
	if payload, ok := domainResp.CommandResponsePayload.(*RecalculateResourcesResponsePayload); ok {
		pbResp.Response = &pbCommands.CommandResponse_RecalculateResourcesResponse{
			RecalculateResourcesResponse: &pbResource.RecalculateResourcesResponse{
				SystemLoad: &pbStation.SystemLoad{
					Cpu:         payload.CPUUsage,
					Memory:      payload.RAMUsage,
					Gpu:         payload.GpuUsage,
					Network:     payload.NetUsage,
					PlayerSlots: payload.PlayerSlots,
				},
			},
		}
	}

	return pbResp
}

//	╭────────────────────────────╮
//	│   WebRTC Signaling Mappers │
//	╰────────────────────────────╯

// mapSignalingFromProto converts protobuf signaling message to domain.
func mapSignalingFromProto(pbMsg *pbWebRTC.WrtcSignalingMessage) *WrtcSignalMessage {
	if pbMsg == nil {
		return nil
	}

	domainMsg := &WrtcSignalMessage{
		SessionID: pbMsg.SessionId,
	}

	switch pbMsg.MessageType {
	case pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER:
		domainMsg.MessageType = WrtcSignalMessageTypeOffer
		if sdp := pbMsg.GetSessionDescription(); sdp != nil {
			domainMsg.Payload = sdp.Sdp
		}

	case pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER:
		domainMsg.MessageType = WrtcSignalMessageTypeAnswer
		if sdp := pbMsg.GetSessionDescription(); sdp != nil {
			domainMsg.Payload = sdp.Sdp
		}

	case pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE:
		domainMsg.MessageType = WrtcSignalMessageTypeCandidate
		if candidate := pbMsg.GetIceCandidate(); candidate != nil {
			domainMsg.Payload = candidate.Candidate
			domainMsg.SDPMid = candidate.SdpMid
			//nolint:gosec // G115: an SDP m-line index is small
			domainMsg.SDPMLineIndex = uint16(candidate.SdpMlineIndex)
		}
	default:
		// Other message types carry no payload for the station.
	}

	return domainMsg
}

// mapSignalingToProto converts domain signaling message to protobuf.
func mapSignalingToProto(domainMsg *WrtcSignalMessage) *pbWebRTC.WrtcSignalingMessage {
	if domainMsg == nil {
		return nil
	}

	pbMsg := &pbWebRTC.WrtcSignalingMessage{
		SessionId: domainMsg.SessionID,
	}

	switch domainMsg.MessageType {
	case WrtcSignalMessageTypeOffer:
		pbMsg.MessageType = pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER
		pbMsg.Payload = &pbWebRTC.WrtcSignalingMessage_SessionDescription{
			SessionDescription: &pbWebRTC.SessionDescription{
				Sdp:  domainMsg.Payload,
				Type: "offer",
			},
		}

	case WrtcSignalMessageTypeAnswer:
		pbMsg.MessageType = pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER
		pbMsg.Payload = &pbWebRTC.WrtcSignalingMessage_SessionDescription{
			SessionDescription: &pbWebRTC.SessionDescription{
				Sdp:  domainMsg.Payload,
				Type: "answer",
			},
		}

	case WrtcSignalMessageTypeCandidate:
		pbMsg.MessageType = pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE
		pbMsg.Payload = &pbWebRTC.WrtcSignalingMessage_IceCandidate{
			IceCandidate: &pbWebRTC.IceCandidate{
				Candidate:     domainMsg.Payload,
				SdpMid:        domainMsg.SDPMid,
				SdpMlineIndex: int32(domainMsg.SDPMLineIndex),
			},
		}
	}

	return pbMsg
}
