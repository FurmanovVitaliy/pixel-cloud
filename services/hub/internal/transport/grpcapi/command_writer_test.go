package grpcapi

import (
	"context"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbSession "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeDataStream records what the writer sends to the station.
type fakeDataStream struct {
	pb.StationNodeHub_StreamDataServer
	sent []*pb.HubMessage
}

func (f *fakeDataStream) Send(msg *pb.HubMessage) error {
	f.sent = append(f.sent, msg)
	return nil
}

func sessionCommand(cmdType stations.CommandType) stations.CommandMessage {
	msg := stations.NewCommandBuilder[stations.SessionCommandPayload](cmdType).
		Build(stations.SessionCommandPayload{SessionID: "session-1"})
	msg.ID = "cmd-1"

	return msg
}

func TestToProto_SessionCommands(t *testing.T) {
	t.Parallel()

	writer := &CommandStreamWriter{}

	createMsg := stations.NewCommandBuilder[stations.CreatePlaySessionPayload](stations.CommandTypeCreatePlaySession).
		Build(stations.CreatePlaySessionPayload{
			GameID: "game-1", Username: "alice", SessionID: "session-1",
			Platform: "PLATFORM_LINUX", InputType: "INPUT_KEYBOARD",
			InputVendor: "045e", InputProduct: "028e", DisplayWidth: 1920, DisplayHeight: 1080,
		})
	createMsg.ID = "cmd-1"
	createMsg.Timeout = 30 * time.Second // what SendCommand gives a command without its own
	create := writer.toProto(createMsg)
	require.NotNil(t, create)
	cmd := create.GetCommand()
	assert.Equal(t, "cmd-1", cmd.GetTaskId())
	// The timeout reaches the station in seconds.
	assert.Equal(t, int64(30), cmd.GetTimeoutSeconds())
	createPayload := cmd.GetCreatePlaySession()
	require.NotNil(t, createPayload)
	assert.Equal(t, "game-1", createPayload.GetGameId())
	assert.Equal(t, "alice", createPayload.GetUsername())
	assert.Equal(t, "session-1", createPayload.GetSessionId())
	assert.Equal(t, pbSession.Platform_PLATFORM_LINUX, createPayload.GetPlayerEnv().GetPlatform())
	assert.Equal(t, pbSession.Input_INPUT_KEYBOARD, createPayload.GetPlayerEnv().GetInputType())
	assert.Equal(t, "045e", createPayload.GetPlayerEnv().GetInputVendor())
	assert.Equal(t, int32(1080), createPayload.GetPlayerEnv().GetDisplayHeight())

	start := writer.toProto(sessionCommand(stations.CommandTypeStartPlaySession)).GetCommand()
	assert.Equal(t, "cmd-1", start.GetTaskId())
	assert.Equal(t, "session-1", start.GetStartPlaySession().GetSessionId())

	pause := writer.toProto(sessionCommand(stations.CommandTypePausePlaySession)).GetCommand()
	assert.Equal(t, "cmd-1", pause.GetTaskId())
	assert.Equal(t, "session-1", pause.GetPausePlaySession().GetSessionId())

	stop := writer.toProto(sessionCommand(stations.CommandTypeStopPlaySession)).GetCommand()
	assert.Equal(t, "cmd-1", stop.GetTaskId())
	assert.Equal(t, "session-1", stop.GetStopPlaySession().GetSessionId())
}

func TestSend_UnsupportedCommandFails(t *testing.T) {
	t.Parallel()

	stream := &fakeDataStream{}
	writer := &CommandStreamWriter{stream: stream}

	err := writer.Send(context.Background(), stations.CommandMessage{ID: "cmd-1", CommandType: "bogus"})

	require.ErrorIs(t, err, ErrUnsupportedCommand, "got %v", err)
	assert.Empty(t, stream.sent)
}
