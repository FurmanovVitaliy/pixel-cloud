package grpcapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbResourceCmd "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands/resource"
	pbSessionCmd "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands/session"
	pbSession "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
)

// ErrUnsupportedCommand means the command cannot be serialized for the station.
var ErrUnsupportedCommand = errors.New("unsupported command")

// CommandStreamWriter sends command messages over a gRPC stream.
type CommandStreamWriter struct {
	stream pb.StationNodeHub_StreamDataServer
}

// NewCommandStreamWriter creates a writer around the given data stream.
func NewCommandStreamWriter(stream pb.StationNodeHub_StreamDataServer) stations.CommandWriter {
	return &CommandStreamWriter{stream: stream}
}

// Send serializes a command message and pushes it onto the stream.
func (w *CommandStreamWriter) Send(ctx context.Context, msg stations.CommandMessage) error {
	protoCMD := w.toProto(msg)
	if protoCMD == nil {
		return fmt.Errorf("%w: %s", ErrUnsupportedCommand, msg.CommandType)
	}

	return w.stream.Send(protoCMD)
}

// Close ends the writer; the stream is closed by its owner.
func (w *CommandStreamWriter) Close() error {
	return nil
}

func (w *CommandStreamWriter) toProto(msg stations.CommandMessage) *pb.HubMessage {
	switch msg.CommandType {
	case stations.CommandTypeRecalculateResources:
		return &pb.HubMessage{
			Payload: &pb.HubMessage_Command{
				Command: &pbCommands.CommandMessage{
					TaskId:         msg.ID,
					Priority:       msg.Priority,
					TimeoutSeconds: int64(msg.Timeout / time.Second),
					MaxRetries:     msg.MaxRetries,
					Command: &pbCommands.CommandMessage_RecalculateResources{
						RecalculateResources: &pbResourceCmd.RecalculateResources{},
					},
				},
			},
		}
	case stations.CommandTypeCreatePlaySession:
		payload, err := stations.ExtractPayload[stations.CreatePlaySessionPayload](msg)
		if err != nil {
			return nil
		}

		return sessionEnvelope(msg, &pbCommands.CommandMessage{
			Command: &pbCommands.CommandMessage_CreatePlaySession{
				CreatePlaySession: &pbSessionCmd.CreatePlaySession{
					GameId:    payload.GameID,
					GameName:  payload.GameName,
					Username:  payload.Username,
					SessionId: payload.SessionID,
					PlayerEnv: &pbSession.PlayerEnv{
						Platform:      pbSession.Platform(pbSession.Platform_value[payload.Platform]),
						DisplayWidth:  int32(payload.DisplayWidth),  //nolint:gosec // G115: the value came from an int32 field of the player's request
						DisplayHeight: int32(payload.DisplayHeight), //nolint:gosec // G115: the value came from an int32 field of the player's request
						InputType:     pbSession.Input(pbSession.Input_value[payload.InputType]),
						InputVendor:   payload.InputVendor,
						InputProduct:  payload.InputProduct,
					},
				},
			},
		})
	case stations.CommandTypeStartPlaySession:
		payload, err := stations.ExtractPayload[stations.SessionCommandPayload](msg)
		if err != nil {
			return nil
		}

		return sessionEnvelope(msg, &pbCommands.CommandMessage{
			Command: &pbCommands.CommandMessage_StartPlaySession{
				StartPlaySession: &pbSessionCmd.StartPlaySession{SessionId: payload.SessionID},
			},
		})
	case stations.CommandTypePausePlaySession:
		payload, err := stations.ExtractPayload[stations.SessionCommandPayload](msg)
		if err != nil {
			return nil
		}

		return sessionEnvelope(msg, &pbCommands.CommandMessage{
			Command: &pbCommands.CommandMessage_PausePlaySession{
				PausePlaySession: &pbSessionCmd.PausePlaySession{SessionId: payload.SessionID},
			},
		})
	case stations.CommandTypeStopPlaySession:
		payload, err := stations.ExtractPayload[stations.SessionCommandPayload](msg)
		if err != nil {
			return nil
		}

		return sessionEnvelope(msg, &pbCommands.CommandMessage{
			Command: &pbCommands.CommandMessage_StopPlaySession{
				StopPlaySession: &pbSessionCmd.StopPlaySession{SessionId: payload.SessionID},
			},
		})
	default:
		return nil
	}
}

// sessionEnvelope fills the common fields of a session command and wraps it for the stream.
func sessionEnvelope(msg stations.CommandMessage, cmd *pbCommands.CommandMessage) *pb.HubMessage {
	cmd.TaskId = msg.ID
	cmd.Priority = msg.Priority
	cmd.TimeoutSeconds = int64(msg.Timeout / time.Second)
	cmd.MaxRetries = msg.MaxRetries

	return &pb.HubMessage{Payload: &pb.HubMessage_Command{Command: cmd}}
}
