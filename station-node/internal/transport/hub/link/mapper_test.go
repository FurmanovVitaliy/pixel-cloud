package link

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbResource "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands/resource"
	pbSession "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands/session"
	pbPlayer "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
)

// The station's reports reach the hub as its task messages; no report is no message.
func TestMapTaskToProto(t *testing.T) {
	t.Parallel()

	assert.Nil(t, mapTaskToProto(nil))

	ended := mapTaskToProto(&Task{Type: TaskTypeSessionEnded, Payload: &SessionEndedPayload{SessionID: "s1"}})
	assert.Equal(t, "s1", ended.GetSessionEnded().GetSessionId())

	games := mapTaskToProto(&Task{Type: TaskTypeGamesWithHash, Payload: &GamesWithHashPayload{
		Hash: "h",
		Games: []library.Game{{
			ID: "g1", Name: "Portal", Folder: "portal", URL: "u", Poster: "p", Platform: "linux", Rating: 9,
			Summary: "s", Trailers: []string{"t"}, Screenshots: []string{"sc"}, Genres: []string{"g"},
			ReleaseDate: 2007, AgeRating: "12", Publisher: "Valve", Developer: "Valve", SteamAppID: 400,
		}},
	}}).GetGamesWithHash()
	assert.Equal(t, "h", games.GetGamesHash())
	require.Len(t, games.GetGames(), 1)

	g := games.GetGames()[0]
	assert.Equal(t, []any{"g1", "Portal", "portal", "u", "p", "linux", float32(9), "s", "12", "Valve", "Valve", uint32(400), int32(2007)},
		[]any{
			g.GetId(), g.GetName(), g.GetFolder(), g.GetUrl(), g.GetPosterUrl(), g.GetPlatform(), g.GetRating(), g.GetSummary(),
			g.GetAgeRating(), g.GetPublisher(), g.GetDeveloper(), g.GetSteamAppId(), g.GetReleaseDate(),
		})
	assert.Equal(t, []string{"t"}, g.GetTrailers())
	assert.Equal(t, []string{"sc"}, g.GetScreenshots())
	assert.Equal(t, []string{"g"}, g.GetGenres())

	assert.Nil(t, mapTaskToProto(&Task{}).GetPayload(), "a task of no kind is an empty message")
}

// Each command of the hub becomes the station's command with what the hub said.
func TestMapCommandFromProto(t *testing.T) {
	t.Parallel()

	assert.Nil(t, mapCommandFromProto(nil))

	recalc := mapCommandFromProto(&pbCommands.CommandMessage{TaskId: "t", Command: &pbCommands.CommandMessage_RecalculateResources{
		RecalculateResources: &pbResource.RecalculateResources{},
	}})
	assert.Equal(t, &Command{ID: "t", CommandType: CommandTypeRecalculateResources}, recalc)

	create := mapCommandFromProto(&pbCommands.CommandMessage{TaskId: "t", Command: &pbCommands.CommandMessage_CreatePlaySession{
		CreatePlaySession: &pbSession.CreatePlaySession{
			SessionId: "s", Username: "alice", GameId: "g", GameName: "Portal",
			PlayerEnv: &pbPlayer.PlayerEnv{
				Platform: pbPlayer.Platform_PLATFORM_LINUX, InputType: pbPlayer.Input_INPUT_GAMEPAD,
				InputVendor: "045e", InputProduct: "028e", DisplayWidth: 2560, DisplayHeight: 1440,
			},
		},
	}})
	assert.Equal(t, CommandTypeCreatePlaySession, create.CommandType)
	assert.Equal(t, &CreatePlaySessionPayload{
		SessionID: "s", Username: "alice", GameID: "g", GameName: "Portal", Platform: "PLATFORM_LINUX",
		InputType: "INPUT_GAMEPAD", InputVendor: "045e", InputProduct: "028e", DisplayWidth: 2560, DisplayHeight: 1440,
	}, create.CommandPayload)

	noEnv := mapCommandFromProto(&pbCommands.CommandMessage{Command: &pbCommands.CommandMessage_CreatePlaySession{
		CreatePlaySession: &pbSession.CreatePlaySession{SessionId: "s"},
	}})
	assert.Equal(t, &CreatePlaySessionPayload{SessionID: "s"}, noEnv.CommandPayload)

	empty := mapCommandFromProto(&pbCommands.CommandMessage{Command: &pbCommands.CommandMessage_CreatePlaySession{}})
	assert.Nil(t, empty.CommandPayload, "a create without its body has no payload")

	for typ, cmd := range map[CommandType]*pbCommands.CommandMessage{
		CommandTypeStartPlaySession: {Command: &pbCommands.CommandMessage_StartPlaySession{StartPlaySession: &pbSession.StartPlaySession{SessionId: "s"}}},
		CommandTypePausePlaySession: {Command: &pbCommands.CommandMessage_PausePlaySession{PausePlaySession: &pbSession.PausePlaySession{SessionId: "s"}}},
		CommandTypeStopPlaySession:  {Command: &pbCommands.CommandMessage_StopPlaySession{StopPlaySession: &pbSession.StopPlaySession{SessionId: "s"}}},
	} {
		got := mapCommandFromProto(cmd)
		assert.Equal(t, typ, got.CommandType)
		assert.Equal(t, &SessionCommandPayload{SessionID: "s"}, got.CommandPayload)
	}

	assert.Empty(t, mapCommandFromProto(&pbCommands.CommandMessage{TaskId: "t"}).CommandType, "an unknown command has no type")
}

// The station's answers reach the hub with their status, code, time and payload.
func TestMapCommandResponseToProto(t *testing.T) {
	t.Parallel()

	assert.Nil(t, mapCommandResponseToProto(nil))

	for status, want := range map[CommandStatus]pbCommands.CommandStatus{
		CommandStatusPending:   pbCommands.CommandStatus_COMMAND_STATUS_PENDING,
		CommandStatusCompleted: pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED,
		CommandStatusFailed:    pbCommands.CommandStatus_COMMAND_STATUS_FAILED,
		CommandStatusTimeout:   pbCommands.CommandStatus_COMMAND_STATUS_TIMED_OUT,
	} {
		assert.Equal(t, want, mapCommandResponseToProto(&CommandResponse{Status: status}).GetStatus(), status)
	}

	resp := mapCommandResponseToProto(&CommandResponse{
		ID: "t", ErrorCode: "C", ErrorMessage: "m", ExecutionTime: 1500 * time.Millisecond,
		CommandResponsePayload: &RecalculateResourcesResponsePayload{CPUUsage: 1, RAMUsage: 2, GpuUsage: 3, NetUsage: 4, PlayerSlots: 5},
	})
	assert.Equal(t, []any{"t", "C", "m", int64(1500)}, []any{resp.GetTaskId(), resp.GetErrorCode(), resp.GetErrorMessage(), resp.GetExecutionTimeMs()})

	load := resp.GetRecalculateResourcesResponse().GetSystemLoad()
	assert.Equal(t, []float32{1, 2, 3, 4}, []float32{load.GetCpu(), load.GetMemory(), load.GetGpu(), load.GetNetwork()})
	assert.Equal(t, uint32(5), load.GetPlayerSlots())
}

// Signaling goes both ways: the station's offer and candidates out, the player's answer and
// candidates in; what carries no payload for the station comes in bare.
func TestMapSignaling(t *testing.T) {
	t.Parallel()

	assert.Nil(t, mapSignalingFromProto(nil))
	assert.Nil(t, mapSignalingToProto(nil))

	for _, msg := range []*WrtcSignalMessage{
		{SessionID: "s", MessageType: WrtcSignalMessageTypeOffer, Payload: "v=0 offer"},
		{SessionID: "s", MessageType: WrtcSignalMessageTypeAnswer, Payload: "v=0 answer"},
		{SessionID: "s", MessageType: WrtcSignalMessageTypeCandidate, Payload: "candidate:1", SDPMid: "0", SDPMLineIndex: 2},
	} {
		assert.Equal(t, msg, mapSignalingFromProto(mapSignalingToProto(msg)), msg.MessageType)
	}

	assert.Equal(t, "offer", mapSignalingToProto(&WrtcSignalMessage{MessageType: WrtcSignalMessageTypeOffer}).GetSessionDescription().GetType())
	assert.Equal(t, &WrtcSignalMessage{SessionID: "s"}, mapSignalingFromProto(&pbWebRTC.WrtcSignalingMessage{
		SessionId: "s", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CLOSE,
	}))
	assert.Equal(t, &WrtcSignalMessage{SessionID: "s", MessageType: WrtcSignalMessageTypeAnswer}, mapSignalingFromProto(&pbWebRTC.WrtcSignalingMessage{
		SessionId: "s", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER,
	}), "an answer without its description")
}
