// Package contract checks the hub as a whole at its edges: a fake station on StationNodeHub, a
// fake auth, and calls as the gateway makes them on gateway_grpc, over real gRPC and a real
// Redis. The edges are what a refactoring of the hub must not change.
package contract

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	pbStation "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/station"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	pbTasks "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/tasks"
	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/app"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/config"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// databases gives each test a Redis database of its own: a starting hub drops what it finds of
// stations and games. go test runs the hub's packages at once, and the others use 10 to 15.
var databases atomic.Int32

// wait bounds every step of a test: the hub answers in milliseconds.
const wait = 10 * time.Second

// freePort is a port nothing listens on now.
func freePort(t *testing.T) int {
	t.Helper()

	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	port := l.Addr().(*net.TCPAddr).Port
	require.NoError(t, l.Close())

	return port
}

// fakeAuth knows the players by their access tokens: "token-<id>" is player id.
type fakeAuth struct {
	sso.UnimplementedAuthServer
}

func (fakeAuth) VerifyAccess(_ context.Context, in *sso.VerifyAccessRequest) (*sso.VerifyAccessResponse, error) {
	rest, ok := strings.CutPrefix(in.GetAccessToken(), "token-")

	id, err := strconv.ParseInt(rest, 10, 64)
	if !ok || err != nil {
		return nil, status.Error(codes.Unauthenticated, "unknown token")
	}

	return &sso.VerifyAccessResponse{UserId: id, Username: "player" + rest}, nil
}

func (fakeAuth) SessionAlive(context.Context, *sso.SessionAliveRequest) (*sso.SessionAliveResponse, error) {
	return &sso.SessionAliveResponse{Alive: true}, nil
}

// hub is a running hub and the addresses of its listeners.
type hub struct {
	stations, gateway string
}

// startHub runs the hub, as cmd/hub does, against fakeAuth; it stops with the test. tune changes
// the config before the hub starts.
func startHub(t *testing.T, tune ...func(*config.Config)) hub {
	t.Helper()

	addr := os.Getenv("HUB_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("HUB_TEST_REDIS_ADDR is not set")
	}

	redisHost, redisPort, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	// 1 to 9; -count reruns the tests after the previous run has ended.
	db := int((databases.Add(1)-1)%9 + 1)

	authListener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	authServer := grpc.NewServer()
	sso.RegisterAuthServer(authServer, fakeAuth{})

	go func() { _ = authServer.Serve(authListener) }()

	t.Cleanup(authServer.Stop)

	cfg := config.Default()
	cfg.Env, cfg.App = "local", config.App{Name: "hub", Version: "test"}
	cfg.GRPC.Host, cfg.GRPC.Port, cfg.GRPC.Timeout = "127.0.0.1", freePort(t), 5*time.Second
	cfg.GatewayGRPC.Port = freePort(t)
	cfg.TLS.Cert, cfg.TLS.Key = "unused.pem", "unused.key"
	cfg.Redis = config.Redis{
		Host: redisHost, Port: redisPort, Password: os.Getenv("HUB_TEST_REDIS_PASSWORD"), DB: db,
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: time.Second, ReadTimeout: time.Second, PoolSize: 10,
	}
	cfg.Auth.Address, cfg.Auth.Secure = authListener.Addr().String(), false
	cfg.GeoIP.Path = "missing.mmdb"
	cfg.Saves.Dir, cfg.Saves.MaxBytes, cfg.Saves.KeepVersions = t.TempDir(), 1<<20, 2
	cfg.Reports.Dir, cfg.Reports.Keep = t.TempDir(), 5

	for _, f := range tune {
		f(&cfg)
	}

	require.NoError(t, cfg.Validate())

	// The hub leaves its stations' leases in Redis for half a minute after it stops: another
	// instance must not take them for gone. The next run that draws the same database would
	// send its commands to those stations, so the database is emptied once the hub has stopped
	// (cleanups run last first: this one after the hub's below).
	t.Cleanup(func() {
		rdb := redis.NewClient(&redis.Options{Addr: addr, Password: cfg.Redis.Password, DB: db})
		defer func() { _ = rdb.Close() }()

		assert.NoError(t, rdb.FlushDB(context.Background()).Err())
	})

	ctx, cancel := context.WithCancel(context.Background())
	log := slog.New(slog.DiscardHandler)

	application, err := app.New(ctx, log, &cfg)
	require.NoError(t, err)

	stopped := make(chan error, 1)

	go func() { stopped <- application.Run(ctx) }()

	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-stopped)
	})

	h := hub{
		stations: net.JoinHostPort(cfg.GRPC.Host, strconv.Itoa(cfg.GRPC.Port)),
		gateway:  net.JoinHostPort(cfg.GatewayGRPC.Host, strconv.Itoa(cfg.GatewayGRPC.Port)),
	}
	for _, target := range []string{h.stations, h.gateway} {
		require.Eventually(t, func() bool {
			c, dialErr := (&net.Dialer{}).DialContext(t.Context(), "tcp", target)
			if dialErr != nil {
				return false
			}

			_ = c.Close()

			return true
		}, wait, 10*time.Millisecond, "the hub does not listen on %s", target)
	}

	return h
}

func dial(t *testing.T, target string) *grpc.ClientConn {
	t.Helper()

	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// player is a logged-in player as the gateway passes them on: their login cookies in the
// grpcgateway-cookie metadata.
func player(ctx context.Context, id int64) context.Context {
	cookie := "access_token=token-" + strconv.FormatInt(id, 10) + "; session_id=0b7c2a52-4d1e-4f6a-9c1e-00000000000" + strconv.FormatInt(id%10, 10)
	return metadata.AppendToOutgoingContext(ctx, "grpcgateway-cookie", cookie)
}

// station is a fake station: registered, with its command stream and its signaling stream.
type station struct {
	t      *testing.T
	client pb.StationNodeHubClient
	name   string
	data   pb.StationNodeHub_StreamDataClient
	// commands are the hub's commands as they come.
	commands chan *pbCommands.CommandMessage
	signals  pb.StationNodeHub_StreamSignalingWebRTCClient
	cancel   context.CancelFunc
}

// connectStation registers a station with games and free slots and opens its streams.
func connectStation(t *testing.T, h hub, games ...*pbGame.GameInfo) *station {
	t.Helper()

	client := pb.NewStationNodeHubClient(dial(t, h.stations))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	reg, err := client.RegisterStation(ctx, &pb.RegisterRequest{
		GeoData:     &pbStation.GeoData{Country: "DE", Latitude: 50.1, Longitude: 8.7},
		StationLoad: &pbStation.SystemLoad{PlayerSlots: 2},
	})
	require.NoError(t, err)
	require.True(t, reg.GetSuccess())
	require.NotEmpty(t, reg.GetStationName())
	assert.Equal(t, pb.Mode_MODE_CIRCLE, reg.GetMode())

	s := &station{t: t, client: client, name: reg.GetStationName(), commands: make(chan *pbCommands.CommandMessage, 10), cancel: cancel}

	s.data, err = client.StreamData(ctx)
	require.NoError(t, err)
	require.NoError(t, s.data.Send(&pb.StationMessage{StationName: s.name}))

	go func() {
		for {
			msg, recvErr := s.data.Recv()
			if recvErr != nil {
				close(s.commands)
				return
			}

			s.commands <- msg.GetCommand()
		}
	}()

	s.task(&pbTasks.TaskMessage{Payload: &pbTasks.TaskMessage_StationLoad{StationLoad: &pbStation.SystemLoad{PlayerSlots: 2}}})
	s.task(&pbTasks.TaskMessage{Payload: &pbTasks.TaskMessage_GamesWithHash{GamesWithHash: &pbGame.GamesWithHash{Games: games, GamesHash: "hash-1"}}})

	s.signals, err = client.StreamSignalingWebRTC(ctx)
	require.NoError(t, err)
	require.NoError(t, s.signals.Send(&pbWebRTC.WrtcSignalingMessage{StationName: s.name}))

	return s
}

func (s *station) task(task *pbTasks.TaskMessage) {
	require.NoError(s.t, s.data.Send(&pb.StationMessage{StationName: s.name, Payload: &pb.StationMessage_StationTaskData{StationTaskData: task}}))
}

// command is the hub's next command; it fails the test if none comes.
func (s *station) command() *pbCommands.CommandMessage {
	s.t.Helper()

	select {
	case cmd, ok := <-s.commands:
		require.True(s.t, ok, "the hub closed the station's stream")
		require.NotNil(s.t, cmd)

		return cmd
	case <-time.After(wait):
		s.t.Fatal("the hub sent no command")
	}

	return nil
}

// answer tells the hub how the command went.
func (s *station) answer(cmd *pbCommands.CommandMessage, result pbCommands.CommandStatus, code string) {
	s.t.Helper()

	require.NoError(s.t, s.data.Send(&pb.StationMessage{StationName: s.name, Payload: &pb.StationMessage_CommandResponse{
		CommandResponse: &pbCommands.CommandResponse{TaskId: cmd.GetTaskId(), Status: result, ErrorCode: code},
	}}))
}

// leave ends the station's streams, as a station that goes off.
func (s *station) leave() {
	s.cancel()
}

// game is a game a station brings, by its id on the station.
func game(sourceID, name string) *pbGame.GameInfo {
	return &pbGame.GameInfo{Id: sourceID, Name: name, Platform: "linux", Folder: name}
}

// libraryGame waits for the game of name in the player's library and returns its id there.
func libraryGame(ctx context.Context, t *testing.T, library pb.GameLibraryClient, name string) string {
	t.Helper()

	var id string

	require.Eventually(t, func() bool {
		resp, err := library.GamesLibrary(ctx, &pb.GamesLibraryRequest{})
		if err != nil {
			return false
		}

		for _, g := range resp.GetGames() {
			if g.GetName() == name {
				id = g.GetId()
				return true
			}
		}

		return false
	}, wait, 20*time.Millisecond, "the station's game never reached the library")

	return id
}

// bind starts a play session of gameID for the player and lets st take it; it returns the
// session's id.
func bind(ctx context.Context, t *testing.T, gw pb.GatewayHubClient, st *station, gameID string) string {
	t.Helper()

	type result struct {
		resp *pb.BindPlayerResponse
		err  error
	}

	done := make(chan result, 1)

	go func() {
		resp, err := gw.BindPlayer(ctx, &pb.BindPlayerRequest{GameId: gameID})
		done <- result{resp, err}
	}()

	create := st.command()
	require.NotNil(t, create.GetCreatePlaySession(), "the first command of a bind is CreatePlaySession")
	st.answer(create, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, "")

	r := <-done
	require.NoError(t, r.err)
	require.True(t, r.resp.GetSuccess())
	assert.Equal(t, create.GetCreatePlaySession().GetSessionId(), r.resp.GetSessionId())

	return r.resp.GetSessionId()
}

const gameSource = "6f1d1a8e-58b0-4b5e-9a3c-0d6c1a2b3c4d"

// A player plays a station's game: the station brings it, the player's bind creates the
// session on it, the signaling passes between them, and the player's leaving pauses it.
func TestHub_APlayerPlaysAStationsGame(t *testing.T) {
	t.Parallel()

	h := startHub(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*wait)
	defer cancel()

	st := connectStation(t, h, game(gameSource, "Game A"))
	conn := dial(t, h.gateway)
	library, gw := pb.NewGameLibraryClient(conn), pb.NewGatewayHubClient(conn)
	alice := player(ctx, 7)

	gameID := libraryGame(alice, t, library, "Game A")
	sessionID := bind(alice, t, gw, st, gameID)

	current, err := gw.CurrentPlay(alice, &pb.CurrentPlayRequest{})
	require.NoError(t, err)
	assert.True(t, current.GetActive())
	assert.Equal(t, gameID, current.GetGameId())
	assert.False(t, current.GetConnected())

	// Another bind of the same game is the same session; nothing is sent to the station.
	again, err := gw.BindPlayer(alice, &pb.BindPlayerRequest{GameId: gameID})
	require.NoError(t, err)
	assert.Equal(t, sessionID, again.GetSessionId())

	// The player connects: the station is asked to start the stream.
	signals, err := gw.StreamSignalingWebRTC(alice)
	require.NoError(t, err)
	require.NoError(t, signals.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: sessionID}))

	start := st.command()
	require.Equal(t, sessionID, start.GetStartPlaySession().GetSessionId())
	st.answer(start, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, "")

	// The station's offer reaches the player, the player's answer the station.
	require.NoError(t, st.signals.Send(&pbWebRTC.WrtcSignalingMessage{
		SessionId: sessionID, MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER,
		Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "offer-sdp", Type: "offer"}},
	}))

	offer, err := signals.Recv()
	require.NoError(t, err)
	assert.Equal(t, "offer-sdp", offer.GetSessionDescription().GetSdp())
	assert.Equal(t, pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER, offer.GetMessageType())

	require.NoError(t, signals.Send(&pbWebRTC.WrtcSignalingMessage{
		SessionId: sessionID, MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER,
		Payload: &pbWebRTC.WrtcSignalingMessage_SessionDescription{SessionDescription: &pbWebRTC.SessionDescription{Sdp: "answer-sdp", Type: "answer"}},
	}))

	answer, err := st.signals.Recv()
	require.NoError(t, err)
	assert.Equal(t, sessionID, answer.GetSessionId())
	assert.Equal(t, "answer-sdp", answer.GetSessionDescription().GetSdp())

	require.Eventually(t, func() bool {
		c, cErr := gw.CurrentPlay(alice, &pb.CurrentPlayRequest{})
		return cErr == nil && c.GetConnected()
	}, wait, 10*time.Millisecond)

	// Another player cannot join the session: to them it does not exist.
	bobSignals, err := gw.StreamSignalingWebRTC(player(ctx, 8))
	require.NoError(t, err)
	require.NoError(t, bobSignals.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: sessionID}))
	_, err = bobSignals.Recv()
	assert.Equal(t, codes.NotFound, status.Code(err))

	// The player leaves: the station pauses the session, which waits for them.
	// The player's stream ends, with no error, once the station has answered.
	require.NoError(t, signals.CloseSend())

	pause := st.command()
	require.Equal(t, sessionID, pause.GetPausePlaySession().GetSessionId())
	st.answer(pause, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, "")

	_, err = signals.Recv()
	require.ErrorIs(t, err, io.EOF)

	// The player ends the game: the station stops it, and the player has no session.
	ended := make(chan error, 1)

	go func() {
		_, endErr := gw.EndPlay(alice, &pb.EndPlayRequest{GameId: gameID})
		ended <- endErr
	}()

	stop := st.command()
	require.Equal(t, sessionID, stop.GetStopPlaySession().GetSessionId())
	st.answer(stop, pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED, "")
	require.NoError(t, <-ended)

	current, err = gw.CurrentPlay(alice, &pb.CurrentPlayRequest{})
	require.NoError(t, err)
	assert.False(t, current.GetActive())
}

// A player has one session in the whole system: a bind of another game is refused while one
// is open.
func TestHub_OneSessionAPlayer(t *testing.T) {
	t.Parallel()

	h := startHub(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*wait)
	defer cancel()

	st := connectStation(t, h, game(gameSource, "Game A"), game("7a2e3b4c-5d6e-4f70-8192-a3b4c5d6e7f8", "Game B"))
	conn := dial(t, h.gateway)
	library, gw := pb.NewGameLibraryClient(conn), pb.NewGatewayHubClient(conn)
	alice := player(ctx, 7)

	gameA, gameB := libraryGame(alice, t, library, "Game A"), libraryGame(alice, t, library, "Game B")
	bind(alice, t, gw, st, gameA)

	_, err := gw.BindPlayer(alice, &pb.BindPlayerRequest{GameId: gameB})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

// What the player is told when no station takes the session: a station refusing for its Steam
// client says so; with every station gone there is no free station.
func TestHub_RefusedBinds(t *testing.T) {
	t.Parallel()

	h := startHub(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*wait)
	defer cancel()

	st := connectStation(t, h, game(gameSource, "Game A"))
	conn := dial(t, h.gateway)
	library, gw := pb.NewGameLibraryClient(conn), pb.NewGatewayHubClient(conn)
	alice := player(ctx, 7)
	gameID := libraryGame(alice, t, library, "Game A")

	done := make(chan error, 1)

	go func() {
		_, err := gw.BindPlayer(alice, &pb.BindPlayerRequest{GameId: gameID})
		done <- err
	}()

	create := st.command()
	st.answer(create, pbCommands.CommandStatus_COMMAND_STATUS_FAILED, "STEAM_NOT_READY")
	assert.Equal(t, codes.Unavailable, status.Code(<-done))

	// The refused player has no session.
	current, err := gw.CurrentPlay(alice, &pb.CurrentPlayRequest{})
	require.NoError(t, err)
	assert.False(t, current.GetActive())

	st.leave()

	require.Eventually(t, func() bool {
		_, bindErr := gw.BindPlayer(alice, &pb.BindPlayerRequest{GameId: gameID})
		return status.Code(bindErr) == codes.Unavailable || status.Code(bindErr) == codes.NotFound
	}, wait, 20*time.Millisecond, "a bind with the only station gone")
}

// The gateway's API is for logged-in players: without the cookies or with a token auth does
// not know, every call is refused.
func TestHub_ThePlayersAPIWantsALogin(t *testing.T) {
	t.Parallel()

	h := startHub(t)

	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()

	conn := dial(t, h.gateway)
	library, gw := pb.NewGameLibraryClient(conn), pb.NewGatewayHubClient(conn)
	stranger := metadata.AppendToOutgoingContext(ctx, "grpcgateway-cookie", "access_token=forged; session_id=0b7c2a52-4d1e-4f6a-9c1e-000000000001")

	for name, caller := range map[string]context.Context{"anonymous": ctx, "unknown token": stranger} {
		_, err := library.GamesLibrary(caller, &pb.GamesLibraryRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: GamesLibrary", name)

		_, err = gw.BindPlayer(caller, &pb.BindPlayerRequest{GameId: gameSource})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: BindPlayer", name)

		_, err = gw.CurrentPlay(caller, &pb.CurrentPlayRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: CurrentPlay", name)

		_, err = gw.IceServers(caller, &pb.IceServersRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: IceServers", name)

		// A stranger is told to log in before anything is said of what they sent.
		_, err = gw.BindPlayer(caller, &pb.BindPlayerRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: BindPlayer, empty", name)

		_, err = gw.PlayerKeys(caller, &pb.PlayerKeysRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: PlayerKeys", name)

		_, err = gw.AddPlayerDevice(caller, &pb.AddPlayerDeviceRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: AddPlayerDevice", name)

		_, err = gw.RemovePlayerDevice(caller, &pb.RemovePlayerDeviceRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: RemovePlayerDevice", name)

		_, err = gw.SetNextArchiveKeys(caller, &pb.SetNextArchiveKeysRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: SetNextArchiveKeys", name)

		_, err = gw.SetSteamSignIn(caller, &pb.SetSteamSignInRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: SetSteamSignIn", name)

		_, err = gw.EndPlay(caller, &pb.EndPlayRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: EndPlay", name)

		_, err = gw.MyStats(caller, &pb.MyStatsRequest{})
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: MyStats", name)

		signals, err := gw.StreamSignalingWebRTC(caller)
		require.NoError(t, err)
		require.NoError(t, signals.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: "0b7c2a52-4d1e-4f6a-9c1e-000000000009"}))
		_, err = signals.Recv()
		assert.Equal(t, codes.Unauthenticated, status.Code(err), "%s: StreamSignalingWebRTC", name)
	}
}

// A station acts only as itself: a name the hub does not know registers again, and the saves of
// a player it does not host are not its to read or write.
func TestHub_AStationActsOnlyAsItself(t *testing.T) {
	t.Parallel()

	h := startHub(t)

	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()

	st := connectStation(t, h, game(gameSource, "Game A"))

	unknown, err := st.client.StreamData(ctx)
	require.NoError(t, err)
	require.NoError(t, unknown.Send(&pb.StationMessage{StationName: "no-such-station"}))
	_, err = unknown.Recv()
	assert.Equal(t, codes.NotFound, status.Code(err))

	named := metadata.AppendToOutgoingContext(ctx, "x-station-name", st.name)

	saves, err := st.client.GetSaves(named, &pb.SavesRequest{User: "user_7"})
	require.NoError(t, err)
	_, err = saves.Recv()
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	upload, err := st.client.PutSaves(named)
	require.NoError(t, err)
	require.NoError(t, upload.Send(&pb.SavesChunk{User: "user_7", Data: []byte("data")}))
	_, err = upload.CloseAndRecv()
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

// The station of a player's session keeps the player's saves while the session lasts: it
// uploads them and gets them back.
func TestHub_TheSessionsStationKeepsThePlayersSaves(t *testing.T) {
	t.Parallel()

	h := startHub(t)

	ctx, cancel := context.WithTimeout(context.Background(), 3*wait)
	defer cancel()

	st := connectStation(t, h, game(gameSource, "Game A"))
	conn := dial(t, h.gateway)
	library, gw := pb.NewGameLibraryClient(conn), pb.NewGatewayHubClient(conn)
	alice := player(ctx, 7)
	bind(alice, t, gw, st, libraryGame(alice, t, library, "Game A"))

	named := metadata.AppendToOutgoingContext(ctx, "x-station-name", st.name)

	upload, err := st.client.PutSaves(named)
	require.NoError(t, err)
	require.NoError(t, upload.Send(&pb.SavesChunk{User: "user_7", Data: []byte("the player's data")}))
	stored, err := upload.CloseAndRecv()
	require.NoError(t, err)
	assert.Positive(t, stored.GetVersion())

	saves, err := st.client.GetSaves(named, &pb.SavesRequest{User: "user_7"})
	require.NoError(t, err)

	var data []byte

	for {
		chunk, recvErr := saves.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}

		require.NoError(t, recvErr)

		data = append(data, chunk.GetData()...)
	}

	assert.Equal(t, "the player's data", string(data))

	// The station already has that version: nothing is sent.
	saves, err = st.client.GetSaves(named, &pb.SavesRequest{User: "user_7", HaveVersion: stored.GetVersion()})
	require.NoError(t, err)
	chunk, err := saves.Recv()
	require.NoError(t, err)
	assert.True(t, chunk.GetUpToDate())
}

// An account is bounded: past its plays a minute and its key changes an hour it is told to wait,
// and for how long, whatever it asks.
func TestHub_AnAccountIsBounded(t *testing.T) {
	t.Parallel()

	h := startHub(t, func(c *config.Config) { c.Limits = config.Limits{PlaysPerMinute: 2, KeyChangesPerHour: 1} })

	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()

	gw := pb.NewGatewayHubClient(dial(t, h.gateway))
	// Accounts of their own: the counts stay in Redis for a minute, over a rerun of the test.
	first := 1000 + time.Now().UnixNano()%1_000_000
	alice, bob := player(ctx, first), player(ctx, first+1)

	for range 2 {
		_, err := gw.BindPlayer(alice, &pb.BindPlayerRequest{GameId: gameSource})
		assert.Equal(t, codes.NotFound, status.Code(err), "no station has the game")
	}

	_, err := gw.BindPlayer(alice, &pb.BindPlayerRequest{GameId: gameSource})
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	assert.Contains(t, status.Convert(err).Message(), "too many requests")

	_, err = gw.BindPlayer(bob, &pb.BindPlayerRequest{GameId: gameSource})
	assert.Equal(t, codes.NotFound, status.Code(err), "another account is counted apart")

	_, err = gw.SetSteamSignIn(alice, &pb.SetSteamSignInRequest{})
	assert.NotEqual(t, codes.ResourceExhausted, status.Code(err))

	_, err = gw.SetSteamSignIn(alice, &pb.SetSteamSignInRequest{})
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}
