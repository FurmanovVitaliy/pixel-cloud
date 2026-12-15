package app

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	pbTasks "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/tasks"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/config"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const gameID = "6f1b2c3d-0000-4000-8000-000000000001"

func freePort(t *testing.T) int {
	t.Helper()

	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer func() { _ = l.Close() }()

	return l.Addr().(*net.TCPAddr).Port
}

func testConfig(t *testing.T) *config.Config {
	t.Helper()

	cfg := config.Default()
	cfg.Env = "dev"
	cfg.HTTP.Port = freePort(t)
	cfg.Station.Port = freePort(t)
	cfg.Station.TLSEnabled = false
	cfg.Games = []config.Game{{Match: "freedoom", Name: "Freedoom + Chocolate Doom"}}

	return &cfg
}

// fakeStation is a station-node as the showcase sees it: it registers, reports Freedoom, answers
// every command, and offers a stream when the game starts.
func fakeStation(ctx context.Context, t *testing.T, port int, stopped chan<- string) {
	t.Helper()

	conn, err := grpc.NewClient("127.0.0.1:"+strconv.Itoa(port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	client := pb.NewStationNodeHubClient(conn)

	require.Eventually(t, func() bool {
		_, regErr := client.RegisterStation(ctx, &pb.RegisterRequest{})
		return regErr == nil
	}, 5*time.Second, 10*time.Millisecond)

	sig, err := client.StreamSignalingWebRTC(ctx)
	require.NoError(t, err)
	require.NoError(t, sig.Send(&pbWebRTC.WrtcSignalingMessage{StationName: "showcase"}))

	data, err := client.StreamData(ctx)
	require.NoError(t, err)
	require.NoError(t, data.Send(&pb.StationMessage{StationName: "showcase", Payload: &pb.StationMessage_StationTaskData{
		StationTaskData: &pbTasks.TaskMessage{Payload: &pbTasks.TaskMessage_GamesWithHash{GamesWithHash: &pbGame.GamesWithHash{
			Games: []*pbGame.GameInfo{{Id: gameID, Name: "freedoom", Folder: "Freedoom"}},
		}}},
	}}))

	go func() {
		for {
			msg, recvErr := data.Recv()
			if recvErr != nil {
				return
			}

			cmd := msg.GetCommand()

			if start := cmd.GetStartPlaySession(); start != nil {
				_ = sig.Send(&pbWebRTC.WrtcSignalingMessage{
					SessionId: start.GetSessionId(), MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER,
					Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "v=0", Type: "offer"}},
				})
			}

			if stop := cmd.GetStopPlaySession(); stop != nil {
				stopped <- stop.GetSessionId()
			}

			_ = data.Send(&pb.StationMessage{StationName: "showcase", Payload: &pb.StationMessage_CommandResponse{
				CommandResponse: &pbCommands.CommandResponse{TaskId: cmd.GetTaskId(), Status: pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED},
			}})
		}
	}()
}

func call(t *testing.T, method, url string, body, out any) int {
	t.Helper()

	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}

	req, err := http.NewRequestWithContext(context.Background(), method, url, &buf)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	if out != nil {
		require.NoError(t, json.NewDecoder(resp.Body).Decode(out))
	}

	return resp.StatusCode
}

// A visitor plays the showcase end to end: the station connects, the catalog shows its game,
// the visitor takes the slot, gets the station's offer over the signaling, and ends the session.
func TestShowcase_EndToEnd(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() { done <- New(slog.New(slog.DiscardHandler), cfg).Run(ctx) }()

	stopped := make(chan string, 1)
	fakeStation(ctx, t, cfg.Station.Port, stopped)

	base := "http://127.0.0.1:" + strconv.Itoa(cfg.HTTP.Port)

	var catalog struct {
		Games []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"games"`
	}

	require.Eventually(t, func() bool {
		call(t, http.MethodGet, base+"/demo/api/catalog", nil, &catalog)
		return len(catalog.Games) == 1
	}, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, "Freedoom + Chocolate Doom", catalog.Games[0].Name)

	var bound struct {
		SessionID string `json:"sessionId"`
		DemoToken string `json:"demoToken"`
	}

	require.Equal(t, http.StatusOK, call(t, http.MethodPost, base+"/demo/api/play",
		map[string]any{"gameId": gameID, "playerEnv": map[string]any{"platform": "PLATFORM_WEB"}}, &bound))
	assert.Equal(t, http.StatusConflict, call(t, http.MethodPost, base+"/demo/api/play", map[string]any{"gameId": gameID}, nil),
		"one visitor at a time")

	ws, resp, err := websocket.DefaultDialer.Dial("ws://127.0.0.1:"+strconv.Itoa(cfg.HTTP.Port)+"/demo/api/signaling?token="+bound.DemoToken, nil)
	require.NoError(t, err)

	_ = resp.Body.Close()

	defer func() { _ = ws.Close() }()

	require.NoError(t, ws.WriteJSON(map[string]any{"session_id": bound.SessionID}))

	var offer map[string]any
	require.NoError(t, ws.ReadJSON(&offer))
	assert.Equal(t, "MESSAGE_TYPE_OFFER", offer["message_type"])
	assert.Equal(t, bound.SessionID, offer["session_id"])

	require.Equal(t, http.StatusOK, call(t, http.MethodPost, base+"/demo/api/end",
		map[string]any{"sessionId": bound.SessionID, "demoToken": bound.DemoToken}, nil))
	assert.Equal(t, bound.SessionID, <-stopped)

	_, _, err = ws.ReadMessage()

	var ce *websocket.CloseError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, 4404, ce.Code, "the session's end closes the visitor's signaling")

	cancel()
	require.NoError(t, <-done)
}

// A port that is taken stops the showcase with an error.
func TestRun_PortTaken(t *testing.T) {
	t.Parallel()

	for _, which := range []string{"http", "station"} {
		cfg := testConfig(t)

		l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)

		port := l.Addr().(*net.TCPAddr).Port
		if which == "http" {
			cfg.HTTP.Port = port
		} else {
			cfg.Station.Port = port
		}

		err = New(slog.New(slog.DiscardHandler), cfg).Run(context.Background())
		require.Error(t, err, which)
		require.NotErrorIs(t, err, context.Canceled, which)

		_ = l.Close()
	}
}
