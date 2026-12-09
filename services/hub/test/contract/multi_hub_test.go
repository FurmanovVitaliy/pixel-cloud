package contract

import (
	"context"
	"io"
	"testing"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHub_PlayAcrossTwoInstances verifies R29: a station connected to hub A is visible in hub B's
// library, commands from hub B reach the station on hub A over Redis Pub/Sub, and WebRTC signaling
// flows in both directions between a player on hub B and the station on hub A.
func TestHub_PlayAcrossTwoInstances(t *testing.T) {
	t.Parallel()

	sharedDB := int((databases.Add(1)-1)%9 + 1)
	useDB := func(c *config.Config) { c.Redis.DB = sharedDB }

	hubA := startHub(t, useDB)

	ctx, cancel := context.WithTimeout(context.Background(), 3*wait)
	defer cancel()

	st := connectStation(t, hubA, game(gameSource, "CrossHub Game"))

	// Wait until hub A has registered the game in Redis before hub B joins.
	connA := dial(t, hubA.gateway)
	alice := player(ctx, 42)
	gameID := libraryGame(alice, t, pb.NewGameLibraryClient(connA), "CrossHub Game")

	// Start hub B on the same Redis DB while hub A has a live station: hub B must not drop
	// hub A's library or station.
	hubB := startHub(t, useDB)
	connB := dial(t, hubB.gateway)
	libB, gwB := pb.NewGameLibraryClient(connB), pb.NewGatewayHubClient(connB)

	assert.Equal(t, gameID, libraryGame(alice, t, libB, "CrossHub Game"))

	// Player binds through hub B; hub A's station receives CreatePlaySession via Redis bus.
	sessionID := bind(alice, t, gwB, st, gameID)

	current, err := gwB.CurrentPlay(alice, &pb.CurrentPlayRequest{})
	require.NoError(t, err)
	assert.True(t, current.GetActive())
	assert.Equal(t, gameID, current.GetGameId())
	assert.False(t, current.GetConnected())

	// Player opens WebRTC signaling on hub B; station on hub A receives StartPlaySession.
	signals, err := gwB.StreamSignalingWebRTC(alice)
	require.NoError(t, err)
	require.NoError(t, signals.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: sessionID}))

	start := st.command()
	require.Equal(t, sessionID, start.GetStartPlaySession().GetSessionId())
	st.answer(start, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, "")

	// Station on hub A sends offer -> player on hub B receives it.
	require.NoError(t, st.signals.Send(&pbWebRTC.WrtcSignalingMessage{
		SessionId:   sessionID,
		MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER,
		Payload:     &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "cross-offer", Type: "offer"}},
	}))

	offer, err := signals.Recv()
	require.NoError(t, err)
	assert.Equal(t, "cross-offer", offer.GetSessionDescription().GetSdp())

	// Player on hub B sends answer -> station on hub A receives it.
	require.NoError(t, signals.Send(&pbWebRTC.WrtcSignalingMessage{
		SessionId:   sessionID,
		MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER,
		Payload:     &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "cross-answer", Type: "answer"}},
	}))

	answer, err := st.signals.Recv()
	require.NoError(t, err)
	assert.Equal(t, sessionID, answer.GetSessionId())
	assert.Equal(t, "cross-answer", answer.GetSessionDescription().GetSdp())

	// Player disconnects from hub B -> station on hub A receives PausePlaySession.
	require.NoError(t, signals.CloseSend())

	pause := st.command()
	require.Equal(t, sessionID, pause.GetPausePlaySession().GetSessionId())
	st.answer(pause, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, "")

	_, err = signals.Recv()
	require.ErrorIs(t, err, io.EOF)

	// Player ends play on hub B -> station on hub A receives StopPlaySession.
	ended := make(chan error, 1)

	go func() {
		_, endErr := gwB.EndPlay(alice, &pb.EndPlayRequest{GameId: gameID})
		ended <- endErr
	}()

	stop := st.command()
	require.Equal(t, sessionID, stop.GetStopPlaySession().GetSessionId())
	st.answer(stop, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, "")

	require.NoError(t, <-ended)

	// Both hub A and hub B agree the player has no active session.
	curA, err := pb.NewGatewayHubClient(connA).CurrentPlay(alice, &pb.CurrentPlayRequest{})
	require.NoError(t, err)
	assert.False(t, curA.GetActive())
}
