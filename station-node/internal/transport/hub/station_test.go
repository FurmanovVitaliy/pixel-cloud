package hub_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbResource "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands/resource"
	pbSession "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands/session"
	pbPlayer "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// These tests hold the station to what the hub sees of it over the StationNodeHub contract:
// registration, the library and the load it reports, the answers to the hub's commands, the
// signaling it relays and the ended sessions. They drive the whole station node, so its insides
// may change while they stay green.

const waitFor = 5 * time.Second

// fakeHub is the hub's side of StationNodeHub: it registers the station as station-1, records
// what the station sends and sends what a test gives it.
type fakeHub struct {
	pb.UnimplementedStationNodeHubServer

	mode   pb.Mode
	refuse error // the answer to every registration, when set

	mu         sync.Mutex
	registered []*pb.RegisterRequest

	fromStation chan *pb.StationMessage
	commands    chan *pb.HubMessage
	signalsIn   chan *pbWebRTC.WrtcSignalingMessage
	signalsOut  chan *pbWebRTC.WrtcSignalingMessage
}

func newFakeHub() *fakeHub {
	return &fakeHub{
		fromStation: make(chan *pb.StationMessage, 100),
		commands:    make(chan *pb.HubMessage, 10),
		signalsIn:   make(chan *pbWebRTC.WrtcSignalingMessage, 100),
		signalsOut:  make(chan *pbWebRTC.WrtcSignalingMessage, 10),
	}
}

func (h *fakeHub) RegisterStation(_ context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.registered = append(h.registered, req)
	if h.refuse != nil {
		return nil, h.refuse
	}

	return &pb.RegisterResponse{Success: true, StationName: "station-1", Mode: h.mode}, nil
}

func (h *fakeHub) registrations() []*pb.RegisterRequest {
	h.mu.Lock()
	defer h.mu.Unlock()

	return append([]*pb.RegisterRequest(nil), h.registered...)
}

func (h *fakeHub) StreamData(stream pb.StationNodeHub_StreamDataServer) error {
	go func() {
		for {
			msg, err := stream.Recv()
			if err != nil {
				return
			}

			h.fromStation <- msg
		}
	}()

	for {
		select {
		case <-stream.Context().Done():
			return nil
		case cmd := <-h.commands:
			if err := stream.Send(cmd); err != nil {
				return err
			}
		}
	}
}

func (h *fakeHub) StreamSignalingWebRTC(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error {
	go func() {
		for {
			msg, err := stream.Recv()
			if err != nil {
				return
			}

			h.signalsIn <- msg
		}
	}()

	for {
		select {
		case <-stream.Context().Done():
			return nil
		case msg := <-h.signalsOut:
			if err := stream.Send(msg); err != nil {
				return err
			}
		}
	}
}

// await returns the first message of ch that match takes, skipping the others.
func await[T any](t *testing.T, ch <-chan T, what string, match func(T) bool) T {
	t.Helper()

	deadline := time.After(waitFor)

	for {
		select {
		case msg := <-ch:
			if match(msg) {
				return msg
			}
		case <-deadline:
			t.Fatalf("the hub got no %s", what)
		}
	}
}

// response waits for the station's answer to the hub's command taskID.
func (h *fakeHub) response(t *testing.T, taskID string) *pbCommands.CommandResponse {
	t.Helper()

	msg := await(t, h.fromStation, "answer to "+taskID, func(m *pb.StationMessage) bool {
		return m.GetCommandResponse().GetTaskId() == taskID
	})
	assert.Equal(t, "station-1", msg.GetStationName(), "an answer names its station")

	return msg.GetCommandResponse()
}

// send gives the station a command of the hub.
func (h *fakeHub) send(cmd *pbCommands.CommandMessage) {
	h.commands <- &pb.HubMessage{Payload: &pb.HubMessage_Command{Command: cmd}}
}

type fakeMonitoring struct {
	load monitoring.SystemLoad

	mu    sync.Mutex
	reset int
}

func (f *fakeMonitoring) GetCurrentLoad() monitoring.SystemLoad { return f.load }
func (f *fakeMonitoring) GetAverageLoad() monitoring.SystemLoad { return f.load }

func (f *fakeMonitoring) ResetAndRecalculate(context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.reset++
}

type fakeScanner struct {
	games []library.Game
	hash  string

	mu      sync.Mutex
	rescans int
	modes   []mode.Mode
	modeErr error
}

func (f *fakeScanner) GetGames(context.Context) ([]library.Game, string, error) {
	return f.games, f.hash, nil
}

func (f *fakeScanner) ForceRescan(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.rescans++

	return nil
}

func (f *fakeScanner) SetMode(_ context.Context, m mode.Mode) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.modes = append(f.modes, m)

	return f.modeErr
}

func (f *fakeScanner) modesSet() []mode.Mode {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]mode.Mode(nil), f.modes...)
}

// fakeSessions is the session service; a stream it starts sends an offer and a candidate.
type fakeSessions struct {
	health sessions.Health
	err    error // what every session call fails with, when set

	mu      sync.Mutex
	created []sessions.CreateParams
	started []string
	paused  []string
	stopped []string
	signals []streaming.Signal
	modes   []mode.Mode
	ended   func(sessionID string)
}

func (f *fakeSessions) CreateSession(_ context.Context, params sessions.CreateParams) (*sessions.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.created = append(f.created, params)
	if f.err != nil {
		return nil, f.err
	}

	return &sessions.Session{ID: params.SessionID}, nil
}

func (f *fakeSessions) Launch(context.Context, string, *saves.Keys, sessions.SteamSignIn) (*sessions.Session, error) {
	return nil, errors.New("the hub never launches a session")
}

func (f *fakeSessions) StopSession(_ context.Context, sessionID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stopped = append(f.stopped, sessionID)

	return f.err
}

func (f *fakeSessions) StartStreaming(_ context.Context, sessionID string, sink streaming.SignalSink) error {
	f.mu.Lock()
	f.started = append(f.started, sessionID)
	err := f.err
	f.mu.Unlock()

	if err != nil {
		return err
	}

	sink.SendSignal(streaming.Signal{SessionID: sessionID, Type: streaming.SignalOffer, SDP: "v=0 offer"})
	sink.SendSignal(streaming.Signal{SessionID: sessionID, Type: streaming.SignalCandidate, Candidate: "candidate:1", SDPMid: "0", SDPMLineIndex: 1})

	return nil
}

func (f *fakeSessions) PauseSession(_ context.Context, sessionID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.paused = append(f.paused, sessionID)

	return f.err
}

func (f *fakeSessions) HandleSignal(signal streaming.Signal) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.signals = append(f.signals, signal)

	return nil
}

func (f *fakeSessions) List() []sessions.Session { return nil }
func (f *fakeSessions) AvailableSlots() int      { return 2 }

func (f *fakeSessions) OnSessionEnded(fn func(sessionID string)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.ended = fn
}

func (f *fakeSessions) SetMode(m mode.Mode) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.modes = append(f.modes, m)
}

func (f *fakeSessions) Health() sessions.Health { return f.health }

// calls reads what the session service was asked under its lock.
func (f *fakeSessions) calls(read func(f *fakeSessions)) {
	f.mu.Lock()
	defer f.mu.Unlock()

	read(f)
}

// node is a started station with its fake hub and services.
type node struct {
	locator    link.Locator
	station    *hub.Station
	hub        *fakeHub
	monitoring *fakeMonitoring
	scanner    *fakeScanner
	sessions   *fakeSessions
}

var poznan = link.Location{Country: "Poland", Region: "Greater Poland", City: "Poznan", Lat: 52.4, Lon: 16.9, Timezone: "Europe/Warsaw"}

// startNode starts a station of env with the fake hub; change sets up the fakes before it starts.
// Start's error is returned, the station is stopped at the end of the test.
func startNode(t *testing.T, env string, change func(*node)) (*node, error) {
	t.Helper()

	n := &node{
		locator: link.Locator{Fixed: poznan},
		hub:     newFakeHub(),
		monitoring: &fakeMonitoring{load: monitoring.SystemLoad{
			CPU: 12, RAM: 34, GPU: 56, NET: 7, Custom: map[string]float32{monitoring.CustomMetricPlayerSlots: 2},
		}},
		scanner: &fakeScanner{games: []library.Game{{ID: "g1", Name: "Portal", Folder: "portal", Platform: "linux"}}, hash: "hash-1"},
		sessions: &fakeSessions{health: sessions.Health{
			Versions: map[string]string{"station": "1.2.3"}, Problems: []string{"no GPU encoder"},
		}},
	}
	if change != nil {
		change(n)
	}

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	pb.RegisterStationNodeHubServer(srv, n.hub)

	go func() { _ = srv.Serve(lis) }()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	n.station = hub.New(slog.New(slog.DiscardHandler), conn, hub.Services{
		MonitoringService: n.monitoring,
		ScannerService:    n.scanner,
		SessionService:    n.sessions,
	}, env).WithLocation(n.locator)

	startErr := n.station.Start(context.Background())

	t.Cleanup(func() {
		require.NoError(t, n.station.Stop())

		_ = conn.Close()

		srv.Stop()
	})

	return n, startErr
}

func started(t *testing.T, change func(*node)) *node {
	t.Helper()

	n, err := startNode(t, "prod", change)
	require.NoError(t, err)

	return n
}

// The station registers with its place and what it runs on, and the hub's mode sets how it
// scans and runs games.
func TestStation_RegistersWithItsPlaceAndHealthAndTakesTheHubsMode(t *testing.T) {
	t.Parallel()

	n := started(t, func(n *node) { n.hub.mode = pb.Mode_MODE_STEAM })

	regs := n.hub.registrations()
	require.Len(t, regs, 1)

	geo := regs[0].GetGeoData()
	assert.Equal(t, []any{"Poland", "Greater Poland", "Poznan", 52.4, 16.9, "Europe/Warsaw"},
		[]any{geo.GetCountry(), geo.GetRegion(), geo.GetCity(), geo.GetLatitude(), geo.GetLongitude(), geo.GetTimezone()})
	assert.Equal(t, map[string]string{"station": "1.2.3"}, regs[0].GetHealth().GetVersions())
	assert.Equal(t, []string{"no GPU encoder"}, regs[0].GetHealth().GetProblems())

	assert.Equal(t, "station-1", n.station.HubName())
	assert.Equal(t, []mode.Mode{mode.Steam}, n.scanner.modesSet())
	n.sessions.calls(func(f *fakeSessions) { assert.Equal(t, []mode.Mode{mode.Steam}, f.modes) })

	hello := await(t, n.hub.fromStation, "command stream handshake", func(*pb.StationMessage) bool { return true })
	assert.Equal(t, "station-1", hello.GetStationName())
	assert.Nil(t, hello.GetPayload(), "the handshake carries only the name")

	sig := await(t, n.hub.signalsIn, "signaling handshake", func(*pbWebRTC.WrtcSignalingMessage) bool { return true })
	assert.Equal(t, "station-1", sig.GetStationName())
}

// A hub of an older version sends no mode: the station runs the circle one.
func TestStation_RunsTheCircleModeWhenTheHubSaysNone(t *testing.T) {
	t.Parallel()

	n := started(t, nil)

	assert.Equal(t, []mode.Mode{mode.Circle}, n.scanner.modesSet())
}

// On start the station scans its library and reports it with its hash, and reports its load
// with the free player slots.
func TestStation_ReportsItsLibraryAndLoadOnStart(t *testing.T) {
	t.Parallel()

	n := started(t, nil)

	// The two go in either order.
	var games, load *pb.StationMessage

	await(t, n.hub.fromStation, "library and load", func(m *pb.StationMessage) bool {
		switch {
		case m.GetStationTaskData().GetGamesWithHash() != nil:
			games = m
		case m.GetStationTaskData().GetStationLoad() != nil:
			load = m
		}

		return games != nil && load != nil
	})

	assert.Equal(t, "station-1", games.GetStationName())
	assert.Equal(t, "station-1", load.GetStationName())

	reported := games.GetStationTaskData().GetGamesWithHash()
	assert.Equal(t, "hash-1", reported.GetGamesHash())
	require.Len(t, reported.GetGames(), 1)

	game := reported.GetGames()[0]
	assert.Equal(t, []string{"g1", "Portal", "portal", "linux"}, []string{game.GetId(), game.GetName(), game.GetFolder(), game.GetPlatform()})

	n.scanner.mu.Lock()
	assert.Equal(t, 1, n.scanner.rescans, "the library is scanned before it is reported")
	n.scanner.mu.Unlock()

	l := load.GetStationTaskData().GetStationLoad()
	assert.Equal(t, []float32{12, 34, 56, 7}, []float32{l.GetCpu(), l.GetMemory(), l.GetGpu(), l.GetNetwork()})
	assert.Equal(t, uint32(2), l.GetPlayerSlots())
}

// The hub's resource command is answered with the station's load, measured anew.
func TestStation_AnswersTheResourceCommand(t *testing.T) {
	t.Parallel()

	n := started(t, nil)

	n.hub.send(&pbCommands.CommandMessage{TaskId: "recalc", Command: &pbCommands.CommandMessage_RecalculateResources{
		RecalculateResources: &pbResource.RecalculateResources{},
	}})

	resp := n.hub.response(t, "recalc")
	assert.Equal(t, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, resp.GetStatus())

	load := resp.GetRecalculateResourcesResponse().GetSystemLoad()
	assert.Equal(t, []float32{12, 34, 56, 7}, []float32{load.GetCpu(), load.GetMemory(), load.GetGpu(), load.GetNetwork()})
	assert.Equal(t, uint32(2), load.GetPlayerSlots())

	n.monitoring.mu.Lock()
	assert.Equal(t, 1, n.monitoring.reset, "the load is measured anew")
	n.monitoring.mu.Unlock()
}

// The hub's session commands reach the session service with what the hub said of the player.
func TestStation_RunsTheHubsSessionCommands(t *testing.T) {
	t.Parallel()

	n := started(t, nil)

	n.hub.send(&pbCommands.CommandMessage{TaskId: "create", Command: &pbCommands.CommandMessage_CreatePlaySession{
		CreatePlaySession: &pbSession.CreatePlaySession{
			SessionId: "s1", Username: "alice", GameId: "game-1", GameName: "Portal",
			PlayerEnv: &pbPlayer.PlayerEnv{DisplayWidth: 2560, DisplayHeight: 1440, InputVendor: "045e", InputProduct: "028e"},
		},
	}})
	assert.Equal(t, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, n.hub.response(t, "create").GetStatus())

	n.hub.send(&pbCommands.CommandMessage{TaskId: "pause", Command: &pbCommands.CommandMessage_PausePlaySession{
		PausePlaySession: &pbSession.PausePlaySession{SessionId: "s1"},
	}})
	assert.Equal(t, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, n.hub.response(t, "pause").GetStatus())

	n.hub.send(&pbCommands.CommandMessage{TaskId: "stop", Command: &pbCommands.CommandMessage_StopPlaySession{
		StopPlaySession: &pbSession.StopPlaySession{SessionId: "s1"},
	}})
	assert.Equal(t, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, n.hub.response(t, "stop").GetStatus())

	n.sessions.calls(func(f *fakeSessions) {
		assert.Equal(t, []sessions.CreateParams{{
			SessionID: "s1", Username: "alice", GameID: "game-1", GameName: "Portal",
			InputVendor: "045e", InputProduct: "028e", DisplayWidth: 2560, DisplayHeight: 1440,
		}}, f.created)
		assert.Equal(t, []string{"s1"}, f.paused)
		assert.Equal(t, []string{"s1"}, f.stopped)
	})
}

// A command the station cannot run fails with a code the hub tells apart: a session refused
// while Steam gets ready says so, so the player is told why.
func TestStation_TellsTheHubWhyACommandFailed(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		err     error
		command *pbCommands.CommandMessage
		code    string
	}{
		{
			name: "steam not ready",
			err:  fmt.Errorf("start: %w", sessions.ErrSteamNotReady),
			command: &pbCommands.CommandMessage{TaskId: "t", Command: &pbCommands.CommandMessage_CreatePlaySession{
				CreatePlaySession: &pbSession.CreatePlaySession{SessionId: "s1", Username: "alice", GameId: "game-1"},
			}},
			code: link.ErrorCodeSteamNotReady,
		},
		{
			name: "any other failure",
			err:  errors.New("no free game slots"),
			command: &pbCommands.CommandMessage{TaskId: "t", Command: &pbCommands.CommandMessage_CreatePlaySession{
				CreatePlaySession: &pbSession.CreatePlaySession{SessionId: "s1", Username: "alice", GameId: "game-1"},
			}},
			code: "WORKFLOW_ERROR",
		},
		{
			name:    "a session command without its session",
			command: &pbCommands.CommandMessage{TaskId: "t", Command: &pbCommands.CommandMessage_StopPlaySession{StopPlaySession: &pbSession.StopPlaySession{}}},
			code:    "WORKFLOW_ERROR",
		},
		{
			name:    "a command the station does not know",
			command: &pbCommands.CommandMessage{TaskId: "t"},
			code:    "CMD-000",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			n := started(t, func(n *node) { n.sessions.err = tc.err })
			n.hub.send(tc.command)

			resp := n.hub.response(t, "t")
			assert.Equal(t, pbCommands.CommandStatus_COMMAND_STATUS_FAILED, resp.GetStatus())
			assert.Equal(t, tc.code, resp.GetErrorCode())
			assert.NotEmpty(t, resp.GetErrorMessage())

			if tc.err != nil {
				assert.Contains(t, resp.GetErrorMessage(), tc.err.Error())
			}
		})
	}
}

// A stream the hub starts sends the station's offer and candidates to the hub under the station's
// name; the player's answer and candidates come back to the session, an offer is ignored.
func TestStation_RelaysTheSignalingOfASession(t *testing.T) {
	t.Parallel()

	n := started(t, nil)

	n.hub.send(&pbCommands.CommandMessage{TaskId: "start", Command: &pbCommands.CommandMessage_StartPlaySession{
		StartPlaySession: &pbSession.StartPlaySession{SessionId: "s1"},
	}})
	assert.Equal(t, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, n.hub.response(t, "start").GetStatus())

	offer := await(t, n.hub.signalsIn, "offer", func(m *pbWebRTC.WrtcSignalingMessage) bool {
		return m.GetMessageType() == pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER && m.GetSessionId() == "s1"
	})
	assert.Equal(t, "station-1", offer.GetStationName())
	assert.Equal(t, "v=0 offer", offer.GetSessionDescription().GetSdp())
	assert.Equal(t, "offer", offer.GetSessionDescription().GetType())

	candidate := await(t, n.hub.signalsIn, "candidate", func(m *pbWebRTC.WrtcSignalingMessage) bool {
		return m.GetMessageType() == pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE
	})
	assert.Equal(t, "s1", candidate.GetSessionId())
	assert.Equal(t, []any{"candidate:1", "0", int32(1)},
		[]any{candidate.GetIceCandidate().GetCandidate(), candidate.GetIceCandidate().GetSdpMid(), candidate.GetIceCandidate().GetSdpMlineIndex()})

	n.hub.signalsOut <- &pbWebRTC.WrtcSignalingMessage{
		SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER,
		Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "not for the station"}},
	}

	n.hub.signalsOut <- &pbWebRTC.WrtcSignalingMessage{
		SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER,
		Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "v=0 answer", Type: "answer"}},
	}

	n.hub.signalsOut <- &pbWebRTC.WrtcSignalingMessage{
		SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_CANDIDATE,
		Payload: &pbWebRTC.WrtcSignalingMessage_IceCandidate{IceCandidate: &pbWebRTC.IceCandidate{Candidate: "candidate:2", SdpMid: "0", SdpMlineIndex: 0}},
	}

	want := []streaming.Signal{
		{SessionID: "s1", Type: streaming.SignalAnswer, SDP: "v=0 answer"},
		{SessionID: "s1", Type: streaming.SignalCandidate, Candidate: "candidate:2", SDPMid: "0"},
	}

	require.Eventually(t, func() bool {
		var got []streaming.Signal

		n.sessions.calls(func(f *fakeSessions) { got = append(got, f.signals...) })

		return assert.ObjectsAreEqual(want, got)
	}, waitFor, 5*time.Millisecond)

	n.sessions.calls(func(f *fakeSessions) { assert.Equal(t, []string{"s1"}, f.started) })
}

// A session that ended on the station is reported to the hub, which closes it.
func TestStation_ReportsAnEndedSession(t *testing.T) {
	t.Parallel()

	n := started(t, nil)

	var ended func(string)

	n.sessions.calls(func(f *fakeSessions) { ended = f.ended })
	require.NotNil(t, ended, "the station listens for ended sessions")
	ended("s1")

	msg := await(t, n.hub.fromStation, "ended session", func(m *pb.StationMessage) bool {
		return m.GetStationTaskData().GetSessionEnded() != nil
	})
	assert.Equal(t, "s1", msg.GetStationTaskData().GetSessionEnded().GetSessionId())
	assert.Equal(t, "station-1", msg.GetStationName())
}

// A station the hub refuses does not start in production, at the first refusal; in the local and
// dev environments it runs on its own.
func TestStation_WithoutTheHub(t *testing.T) {
	t.Parallel()

	refused := status.Error(codes.PermissionDenied, "not this station")

	for _, tc := range []struct {
		env    string
		starts bool
	}{
		{env: "prod", starts: false},
		{env: "local", starts: true},
		{env: "dev", starts: true},
	} {
		t.Run(tc.env, func(t *testing.T) {
			t.Parallel()

			begin := time.Now()
			n, err := startNode(t, tc.env, func(n *node) { n.hub.refuse = refused })

			if tc.starts {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, hub.ErrFailedToRegisterStation)
			}

			assert.Len(t, n.hub.registrations(), 1, "a refusal is not asked again")
			assert.Less(t, time.Since(begin), time.Second)
			assert.Empty(t, n.station.HubName())

			select {
			case msg := <-n.hub.fromStation:
				t.Fatalf("a station the hub refused streamed %v", msg)
			case <-time.After(50 * time.Millisecond):
			}
		})
	}
}

// A station that cannot learn its place registers all the same, at an unknown one.
func TestStation_RegistersWhereverItIs(t *testing.T) {
	t.Parallel()

	n := started(t, func(n *node) { n.locator = link.Locator{LookupURL: "https://127.0.0.1:1/"} })

	regs := n.hub.registrations()
	require.Len(t, regs, 1)
	assert.Empty(t, regs[0].GetGeoData().GetCity())
}
