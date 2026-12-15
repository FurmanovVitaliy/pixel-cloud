package grpcapi

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	pbSession "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
	pbStation "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/station"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	pbTasks "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/tasks"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSignalingStream struct {
	pb.StationNodeHub_StreamSignalingWebRTCServer
	sent []*pbWebRTC.WrtcSignalingMessage
}

func (s *fakeSignalingStream) Send(msg *pbWebRTC.WrtcSignalingMessage) error {
	s.sent = append(s.sent, msg)
	return nil
}

func TestCommandStreamWriter_AllCommandsAndErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	stream := &fakeDataStream{}
	w := NewCommandStreamWriter(stream)
	require.NoError(t, w.Close())

	// RecalculateResources + Start/Pause/Stop PlaySession.
	require.NoError(t, w.Send(ctx, stations.CommandMessage{
		ID:          "c1",
		Priority:    1,
		Timeout:     5 * time.Second,
		MaxRetries:  2,
		CommandType: stations.CommandTypeRecalculateResources,
	}))
	require.NotNil(t, stream.sent[0].GetCommand().GetRecalculateResources())

	for _, tc := range []struct {
		typ   stations.CommandType
		check func(*pbCommands.CommandMessage) bool
	}{
		{stations.CommandTypeStartPlaySession, func(c *pbCommands.CommandMessage) bool { return c.GetStartPlaySession().GetSessionId() == "s1" }},
		{stations.CommandTypePausePlaySession, func(c *pbCommands.CommandMessage) bool { return c.GetPausePlaySession().GetSessionId() == "s1" }},
		{stations.CommandTypeStopPlaySession, func(c *pbCommands.CommandMessage) bool { return c.GetStopPlaySession().GetSessionId() == "s1" }},
	} {
		err := w.Send(ctx, stations.CommandMessage{
			ID:          "c-" + string(tc.typ),
			CommandType: tc.typ,
			Payload:     stations.SessionCommandPayload{SessionID: "s1"},
		})
		require.NoError(t, err)

		last := stream.sent[len(stream.sent)-1].GetCommand()
		assert.True(t, tc.check(last), tc.typ)
	}

	// Wrong payload types or unknown command type must return ErrUnsupportedCommand.
	for _, bad := range []stations.CommandMessage{
		{CommandType: stations.CommandTypeCreatePlaySession, Payload: stations.SessionCommandPayload{}},
		{CommandType: stations.CommandTypeStartPlaySession, Payload: stations.RecalculateResourcesPayload{}},
		{CommandType: stations.CommandTypePausePlaySession, Payload: stations.RecalculateResourcesPayload{}},
		{CommandType: stations.CommandTypeStopPlaySession, Payload: stations.RecalculateResourcesPayload{}},
		{CommandType: stations.CommandType("unknown")},
	} {
		err := w.Send(ctx, bad)
		require.ErrorIs(t, err, ErrUnsupportedCommand)
	}
}

func TestSignalingStreamWriter_AllMessageTypes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	stream := &fakeSignalingStream{}
	w := NewSignalingStreamWriter(stream)
	require.NoError(t, w.Close())

	msgs := []stations.WebRTCSignalingMessage{
		{
			SessionID:          "s1",
			MessageType:        stations.WebRTCSignalingMessageTypeOffer,
			SessionDescription: &stations.SessionDescription{SDP: "sdp-offer", Type: "offer"},
		},
		{
			SessionID:          "s1",
			MessageType:        stations.WebRTCSignalingMessageTypeAnswer,
			SessionDescription: &stations.SessionDescription{SDP: "sdp-ans", Type: "answer"},
		},
		{
			SessionID:    "s1",
			MessageType:  stations.WebRTCSignalingMessageTypeCandidate,
			IceCandidate: &stations.IceCandidate{Candidate: "cand", SDPMid: "0", SDPMLineIndex: 1},
		},
		{
			SessionID:   "s1",
			MessageType: stations.WebRTCSignalingMessageTypeClose,
			Error:       "bye",
		},
		{
			SessionID:   "s1",
			MessageType: stations.WebRTCSignalingMessageTypeError,
			Error:       "boom",
		},
		{
			SessionID:   "s1",
			MessageType: stations.WebRTCSignalingMessageType("unknown"),
		},
	}

	for _, m := range msgs {
		require.NoError(t, w.Send(ctx, m))
	}

	require.Len(t, stream.sent, 6)
	assert.Equal(t, pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER, stream.sent[0].GetMessageType())
	assert.Equal(t, "sdp-offer", stream.sent[0].GetSessionDescription().GetSdp())
	assert.Equal(t, pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER, stream.sent[1].GetMessageType())
	assert.Equal(t, pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE, stream.sent[2].GetMessageType())
	assert.Equal(t, "cand", stream.sent[2].GetIceCandidate().GetCandidate())
	assert.Equal(t, pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CLOSE, stream.sent[3].GetMessageType())
	assert.Equal(t, "bye", stream.sent[3].GetError())
	assert.Equal(t, pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ERROR, stream.sent[4].GetMessageType())
	assert.Nil(t, stream.sent[5])
}

func TestMappers_LibrarySignalingStationAndLimits(t *testing.T) {
	t.Parallel()

	// Library mapper
	games := FromGamesToProto([]library.Game{{
		ID:          "g1",
		Name:        "Game",
		URL:         "https://example.com/g",
		Poster:      "https://example.com/p.jpg",
		Platform:    "windows",
		Rating:      90,
		Summary:     "summary",
		Trailers:    []string{"t1"},
		Screenshots: []string{"s1"},
		Genres:      []string{"Action"},
		ReleaseDate: 123456,
		AgeRating:   "18+",
		Publisher:   "Pub",
		Developer:   "Dev",
		SteamAppID:  42,
	}})
	require.Len(t, games, 1)
	assert.Equal(t, "g1", games[0].GetId())
	assert.Equal(t, uint32(42), games[0].GetSteamAppId())

	// Signaling mappers
	dto := ToBindPlayerInputDTO(&pb.BindPlayerRequest{
		GameId: "g1",
		PlayerEnv: &pbSession.PlayerEnv{
			Platform:      pbSession.Platform(1),
			InputType:     pbSession.Input(1),
			InputVendor:   "045e",
			InputProduct:  "028e",
			DisplayWidth:  1920,
			DisplayHeight: 1080,
		},
	}, 52.37, 4.9)
	assert.Equal(t, "g1", dto.GameID)
	assert.Equal(t, 1920, dto.DisplayWidth)
	assert.InDelta(t, 52.37, dto.Lat, 1e-9)

	domSig := ToWebRTCSignalingMessage(&pbWebRTC.WrtcSignalingMessage{
		SessionId:   "s1",
		StationName: "st-1",
		MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER,
		Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{
			SessionDescription: &pbWebRTC.SessionDescription{Sdp: "sdp", Type: "offer"},
		},
	})
	assert.Equal(t, stations.WebRTCSignalingMessageTypeOffer, domSig.MessageType)
	assert.Equal(t, "sdp", domSig.SessionDescription.SDP)

	domCand := ToWebRTCSignalingMessage(&pbWebRTC.WrtcSignalingMessage{
		SessionId:   "s1",
		MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE,
		Payload: &pbWebRTC.WrtcSignalingMessage_IceCandidate{
			IceCandidate: &pbWebRTC.IceCandidate{Candidate: "c1", SdpMid: "0", SdpMlineIndex: 1},
		},
	})
	assert.Equal(t, "c1", domCand.IceCandidate.Candidate)

	for _, typ := range []stations.WebRTCSignalingMessageType{
		stations.WebRTCSignalingMessageTypeOffer,
		stations.WebRTCSignalingMessageTypeAnswer,
		stations.WebRTCSignalingMessageTypeCandidate,
		stations.WebRTCSignalingMessageTypeClose,
		stations.WebRTCSignalingMessageTypeError,
	} {
		pm := FromWebRTCSignalingMessage(&stations.WebRTCSignalingMessage{
			SessionID:          "s1",
			StationName:        "st-1",
			MessageType:        typ,
			SessionDescription: &stations.SessionDescription{SDP: "sdp", Type: "offer"},
			IceCandidate:       &stations.IceCandidate{Candidate: "cand"},
			StationCert:        []byte("cert"),
		})
		assert.Equal(t, string(typ), pm.GetMessageType().String())
		assert.Equal(t, []byte("cert"), pm.GetStationCert())
	}

	// Station mappers + limits
	assert.InDelta(t, 0.0, within(math.NaN(), -90, 90), 1e-9)
	assert.InDelta(t, 0.0, within(100, -90, 90), 1e-9)
	assert.InDelta(t, 45.0, within(45, -90, 90), 1e-9)

	tooManyVers := make(map[string]string, maxVersions+5)
	for i := range maxVersions + 5 {
		tooManyVers[fmt.Sprintf("k-%02d", i)] = "v"
	}

	assert.Len(t, versions(tooManyVers), maxVersions)

	assert.Equal(t, stations.StationMessage{MessageType: stations.StationMessageTypeTask}, ToStationMessage(&pb.StationMessage{
		Payload: &pb.StationMessage_StationTaskData{StationTaskData: nil},
	}))

	loadMsg := ToStationMessage(&pb.StationMessage{
		Payload: &pb.StationMessage_StationTaskData{
			StationTaskData: &pbTasks.TaskMessage{
				Payload: &pbTasks.TaskMessage_StationLoad{
					StationLoad: &pbStation.SystemLoad{Cpu: 10, Memory: 20, Gpu: 30, Network: 40, PlayerSlots: 2},
				},
			},
		},
	})
	assert.Equal(t, stations.TaskTypeLoad, loadMsg.TaskType)
	assert.InDelta(t, float32(10), loadMsg.LoadData.CPU, 1e-6)

	endedMsg := ToStationMessage(&pb.StationMessage{
		Payload: &pb.StationMessage_StationTaskData{
			StationTaskData: &pbTasks.TaskMessage{
				Payload: &pbTasks.TaskMessage_SessionEnded{
					SessionEnded: &pbTasks.SessionEnded{SessionId: "sess-1"},
				},
			},
		},
	})
	assert.Equal(t, stations.TaskTypeSessionEnded, endedMsg.TaskType)
	assert.Equal(t, "sess-1", endedMsg.EndedSessionID)

	cmdNil := ToStationMessage(&pb.StationMessage{
		Payload: &pb.StationMessage_CommandResponse{CommandResponse: nil},
	})
	assert.Equal(t, stations.StationMessageTypeCommandResponse, cmdNil.MessageType)
	assert.Nil(t, cmdNil.CommandResponse)

	cmdOK := ToStationMessage(&pb.StationMessage{
		Payload: &pb.StationMessage_CommandResponse{
			CommandResponse: &pbCommands.CommandResponse{
				TaskId:          "t1",
				Status:          pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED,
				ExecutionTimeMs: 25,
				ErrorMessage:    "e",
				ErrorCode:       "c",
			},
		},
	})
	assert.Equal(t, "t1", cmdOK.CommandResponse.ID)
	assert.Equal(t, 25*time.Millisecond, cmdOK.CommandResponse.ExecutionTime)

	// toReportedGames caps at maxStationGames
	manyGames := make([]*pbGame.GameInfo, maxStationGames+5)
	for i := range manyGames {
		manyGames[i] = &pbGame.GameInfo{Id: fmt.Sprintf("g-%d", i)}
	}

	assert.Len(t, toReportedGames(manyGames), maxStationGames)
}
