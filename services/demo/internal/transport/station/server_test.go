package station

import (
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	pbTasks "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/tasks"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/domain/showcase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// fakeShowcase records what the station's link told it.
type fakeShowcase struct {
	mu        sync.Mutex
	station   showcase.Station
	gone      []showcase.Station
	games     [][]showcase.Game
	ended     []string
	connected chan showcase.Station
}

func newFakeShowcase() *fakeShowcase {
	return &fakeShowcase{connected: make(chan showcase.Station, 4)}
}

func (f *fakeShowcase) StationConnected(st showcase.Station) {
	f.mu.Lock()
	f.station = st
	f.mu.Unlock()

	f.connected <- st
}

func (f *fakeShowcase) StationGone(st showcase.Station) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.gone = append(f.gone, st)
}

func (f *fakeShowcase) StationGames(games []showcase.Game) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.games = append(f.games, games)
}

func (f *fakeShowcase) SessionEnded(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.ended = append(f.ended, id)
}

func (f *fakeShowcase) snapshot() (gone int, games [][]showcase.Game, ended []string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.gone), append([][]showcase.Game(nil), f.games...), append([]string(nil), f.ended...)
}

// serve runs srv on an in-memory listener and returns a station's client of it.
func serve(t *testing.T, srv *Server) pb.StationNodeHubClient {
	t.Helper()

	lis := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	srv.Register(g)

	go func() { _ = g.Serve(lis) }()

	t.Cleanup(g.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return pb.NewStationNodeHubClient(conn)
}

func TestRegisterStation_TheCircleMode(t *testing.T) {
	t.Parallel()

	client := serve(t, New(slog.New(slog.DiscardHandler), newFakeShowcase()))

	resp, err := client.RegisterStation(context.Background(), &pb.RegisterRequest{})
	require.NoError(t, err)
	assert.True(t, resp.GetSuccess())
	assert.Equal(t, "showcase", resp.GetStationName())
	assert.Equal(t, pb.Mode_MODE_CIRCLE, resp.GetMode())
}

// The command stream: games and ended sessions come in, commands go out and wait for their
// answer, and the stream's end takes the station out.
func TestStreamData(t *testing.T) {
	t.Parallel()

	sc := newFakeShowcase()
	client := serve(t, New(slog.New(slog.DiscardHandler), sc))

	ctx := t.Context()

	stream, err := client.StreamData(ctx)
	require.NoError(t, err)

	games := make([]*pbGame.GameInfo, 0, maxGames+1)
	for range maxGames + 1 {
		games = append(games, &pbGame.GameInfo{Id: "g", Name: "freedoom", Folder: "Freedoom"})
	}

	require.NoError(t, stream.Send(&pb.StationMessage{StationName: "showcase", Payload: &pb.StationMessage_StationTaskData{
		StationTaskData: &pbTasks.TaskMessage{Payload: &pbTasks.TaskMessage_GamesWithHash{GamesWithHash: &pbGame.GamesWithHash{Games: games}}},
	}}))

	st := <-sc.connected

	// The station answers every command: Create completed, Start failed.
	go func() {
		for {
			msg, err := stream.Recv()
			if err != nil {
				return
			}

			cmd := msg.GetCommand()
			resp := &pbCommands.CommandResponse{TaskId: cmd.GetTaskId(), Status: pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED}

			switch {
			case cmd.GetCreatePlaySession() != nil:
				assert.Equal(t, int64(120), cmd.GetTimeoutSeconds())
				assert.Equal(t, "demo_guest", cmd.GetCreatePlaySession().GetUsername())
				assert.Equal(t, int32(1280), cmd.GetCreatePlaySession().GetPlayerEnv().GetDisplayWidth())
			case cmd.GetStartPlaySession() != nil:
				assert.Equal(t, int64(30), cmd.GetTimeoutSeconds())

				resp.Status, resp.ErrorMessage = pbCommands.CommandStatus_COMMAND_STATUS_FAILED, "no game"
			}

			// An answer to no command is dropped.
			_ = stream.Send(&pb.StationMessage{StationName: "showcase", Payload: &pb.StationMessage_CommandResponse{
				CommandResponse: &pbCommands.CommandResponse{TaskId: "nobody"},
			}})
			_ = stream.Send(&pb.StationMessage{StationName: "showcase", Payload: &pb.StationMessage_CommandResponse{CommandResponse: resp}})
		}
	}()

	require.NoError(t, st.Command(ctx, showcase.Command{
		Kind: showcase.CommandCreate, SessionID: "s1", GameID: "g", Username: "demo_guest",
		Env: showcase.PlayerEnv{DisplayWidth: 1280},
	}))
	require.ErrorContains(t, st.Command(ctx, showcase.Command{Kind: showcase.CommandStart, SessionID: "s1"}), "no game")
	require.NoError(t, st.Command(ctx, showcase.Command{Kind: showcase.CommandPause, SessionID: "s1"}))
	require.NoError(t, st.Command(ctx, showcase.Command{Kind: showcase.CommandStop, SessionID: "s1"}))

	require.NoError(t, stream.Send(&pb.StationMessage{StationName: "showcase", Payload: &pb.StationMessage_StationTaskData{
		StationTaskData: &pbTasks.TaskMessage{Payload: &pbTasks.TaskMessage_SessionEnded{SessionEnded: &pbTasks.SessionEnded{SessionId: "s1"}}},
	}}))
	require.NoError(t, stream.Send(&pb.StationMessage{StationName: "showcase", Payload: &pb.StationMessage_StationTaskData{
		StationTaskData: &pbTasks.TaskMessage{Payload: &pbTasks.TaskMessage_StationLoad{}},
	}}))

	require.Eventually(t, func() bool { _, _, ended := sc.snapshot(); return len(ended) == 1 }, time.Second, time.Millisecond)

	require.NoError(t, stream.CloseSend())
	require.Eventually(t, func() bool { gone, _, _ := sc.snapshot(); return gone == 1 }, time.Second, time.Millisecond)

	_, reported, ended := sc.snapshot()
	require.Len(t, reported, 1)
	assert.Len(t, reported[0], maxGames, "a report is cut to the most games")
	assert.Equal(t, showcase.Game{ID: "g", Name: "freedoom", Folder: "Freedoom"}, reported[0][0])
	assert.Equal(t, []string{"s1"}, ended)

	require.ErrorIs(t, st.Command(ctx, showcase.Command{Kind: showcase.CommandStop}), errGone, "a gone station takes no command")
}

// A command waits no longer than the station takes to go, its timeout or its context.
func TestCommand_Waits(t *testing.T) {
	t.Parallel()

	l := newLink()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, l.Command(ctx, showcase.Command{Kind: showcase.CommandStop}), context.Canceled, "never sent")

	// Sent, then the context ends while the answer is awaited.
	ctx, cancel = context.WithCancel(context.Background())

	go func() {
		<-l.out
		cancel()
	}()

	require.ErrorIs(t, l.Command(ctx, showcase.Command{Kind: showcase.CommandStop}), context.Canceled)

	// Sent, then the station goes.
	go func() {
		<-l.out
		l.close()
	}()

	require.ErrorIs(t, l.Command(context.Background(), showcase.Command{Kind: showcase.CommandStop}), errGone)
	l.close() // closing twice is fine
}

func TestCommand_Timeout(t *testing.T) {
	t.Parallel()

	l := newLink()

	go func() { <-l.out }()

	start := time.Now()
	err := l.command(context.Background(), showcase.Command{Kind: showcase.CommandStop}, 10*time.Millisecond)
	require.ErrorContains(t, err, "did not answer")
	assert.Less(t, time.Since(start), time.Second)
}

func TestStreams_NameTheStation(t *testing.T) {
	t.Parallel()

	sc := newFakeShowcase()
	client := serve(t, New(slog.New(slog.DiscardHandler), sc))
	ctx := context.Background()

	data, err := client.StreamData(ctx)
	require.NoError(t, err)
	require.NoError(t, data.Send(&pb.StationMessage{}))
	_, err = data.Recv()
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	sig, err := client.StreamSignalingWebRTC(ctx)
	require.NoError(t, err)
	require.NoError(t, sig.Send(&pbWebRTC.WrtcSignalingMessage{}))
	_, err = sig.Recv()
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	// A stream that ends before its first message.
	data, err = client.StreamData(ctx)
	require.NoError(t, err)
	require.NoError(t, data.CloseSend())
	_, err = data.Recv()
	assert.Equal(t, io.EOF, err)

	sig, err = client.StreamSignalingWebRTC(ctx)
	require.NoError(t, err)
	require.NoError(t, sig.CloseSend())
	_, err = sig.Recv()
	assert.Equal(t, io.EOF, err)
}

// A station whose stream breaks off is gone as well.
func TestStreamData_Broken(t *testing.T) {
	t.Parallel()

	sc := newFakeShowcase()
	client := serve(t, New(slog.New(slog.DiscardHandler), sc))

	ctx, cancel := context.WithCancel(context.Background())
	stream, err := client.StreamData(ctx)
	require.NoError(t, err)
	require.NoError(t, stream.Send(&pb.StationMessage{StationName: "showcase"}))
	<-sc.connected
	cancel()

	require.Eventually(t, func() bool { gone, _, _ := sc.snapshot(); return gone == 1 }, time.Second, time.Millisecond)
}

// The signaling of a session goes between the station and the session's connection only.
func TestSignaling(t *testing.T) {
	t.Parallel()

	srv := New(slog.New(slog.DiscardHandler), newFakeShowcase())
	client := serve(t, srv)

	ctx := t.Context()

	require.ErrorIs(t, srv.ToStation(ctx, &pbWebRTC.WrtcSignalingMessage{}), ErrNoSignaling)

	sig, err := client.StreamSignalingWebRTC(ctx)
	require.NoError(t, err)
	require.NoError(t, sig.Send(&pbWebRTC.WrtcSignalingMessage{StationName: "showcase"}))

	fromStation, ok := srv.Attach("s1")
	require.True(t, ok)
	_, ok = srv.Attach("s1")
	assert.False(t, ok, "one connection a session")

	require.Eventually(t, func() bool {
		return srv.ToStation(ctx, &pbWebRTC.WrtcSignalingMessage{SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER}) == nil
	}, time.Second, time.Millisecond)

	got, err := sig.Recv()
	require.NoError(t, err)
	assert.Equal(t, "s1", got.GetSessionId())

	require.NoError(t, sig.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: "other"}))
	require.NoError(t, sig.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: "s1", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER}))

	msg := <-fromStation
	assert.Equal(t, pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_OFFER, msg.GetMessageType())

	// A connection that falls behind loses messages instead of holding the station.
	for range clientBuffer + 1 {
		require.NoError(t, sig.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: "s1"}))
	}

	require.Eventually(t, func() bool { return len(fromStation) == clientBuffer }, time.Second, time.Millisecond)

	srv.Detach("s1", make(chan *pbWebRTC.WrtcSignalingMessage)) // another connection's detach changes nothing
	srv.Close("s1")
	srv.Close("s1")

	for range fromStation {
	}

	again, ok := srv.Attach("s1")
	require.True(t, ok)
	srv.Detach("s1", again)

	_, open := <-again
	assert.False(t, open)

	require.NoError(t, sig.CloseSend())
	require.Eventually(t, func() bool {
		return srv.ToStation(ctx, &pbWebRTC.WrtcSignalingMessage{}) != nil
	}, time.Second, time.Millisecond, "the station's signaling is gone with its stream")

	// A visitor's message waits for room no longer than its context.
	full := make(chan *pbWebRTC.WrtcSignalingMessage)

	srv.mu.Lock()
	srv.signals = full
	srv.mu.Unlock()

	short, stop := context.WithTimeout(ctx, 10*time.Millisecond)
	defer stop()

	require.ErrorIs(t, srv.ToStation(short, &pbWebRTC.WrtcSignalingMessage{}), context.DeadlineExceeded)
}

// signalingStream is a station's signaling stream whose context outlives the handler, unlike
// gRPC's: Recv gives the station's name, then fails once the test lets it; Send holds until the
// test lets it.
type signalingStream struct {
	grpc.ServerStream

	named   bool
	fail    chan struct{}
	sending chan struct{}
	release chan struct{}
}

func (f *signalingStream) Context() context.Context { return context.Background() }

func (f *signalingStream) Recv() (*pbWebRTC.WrtcSignalingMessage, error) {
	if !f.named {
		f.named = true
		return &pbWebRTC.WrtcSignalingMessage{StationName: "showcase"}, nil
	}

	<-f.fail

	return nil, io.EOF
}

func (f *signalingStream) Send(*pbWebRTC.WrtcSignalingMessage) error {
	close(f.sending)
	<-f.release

	return nil
}

// The handler returns only once its sender has stopped: gRPC allows no Send after the handler,
// and the sender must not wait for gRPC to cancel the stream later.
func TestSignaling_TheSenderStopsBeforeTheHandler(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srv := New(slog.New(slog.DiscardHandler), newFakeShowcase())
		stream := &signalingStream{fail: make(chan struct{}), sending: make(chan struct{}), release: make(chan struct{})}

		done := make(chan error, 1)

		go func() { done <- srv.StreamSignalingWebRTC(stream) }()

		synctest.Wait()
		require.NoError(t, srv.ToStation(t.Context(), &pbWebRTC.WrtcSignalingMessage{SessionId: "s1"}))
		<-stream.sending

		close(stream.fail)
		synctest.Wait()

		select {
		case <-done:
			t.Fatal("the handler returned while its sender was sending")
		default:
		}

		close(stream.release)
		require.NoError(t, <-done)
	})
}

// A visitor's data is read and thrown away, and none is ever given back.
func TestSaves(t *testing.T) {
	t.Parallel()

	client := serve(t, New(slog.New(slog.DiscardHandler), newFakeShowcase()))
	ctx := context.Background()

	put, err := client.PutSaves(ctx)
	require.NoError(t, err)
	require.NoError(t, put.Send(&pb.SavesChunk{User: "user_demo_guest", Data: []byte("tar")}))
	require.NoError(t, put.Send(&pb.SavesChunk{Data: []byte("more")}))
	stored, err := put.CloseAndRecv()
	require.NoError(t, err)
	assert.Equal(t, int64(1), stored.GetVersion())

	get, err := client.GetSaves(ctx, &pb.SavesRequest{User: "user_demo_guest"})
	require.NoError(t, err)
	chunk, err := get.Recv()
	require.NoError(t, err)
	assert.True(t, chunk.GetUpToDate())
	assert.Equal(t, "user_demo_guest", chunk.GetUser())

	_, err = client.PutSessionReport(ctx, &pb.SessionReport{SessionId: "s1", Reason: "start"})
	require.NoError(t, err)

	// An upload that breaks off.
	cctx, cancel := context.WithCancel(ctx)
	put, err = client.PutSaves(cctx)
	require.NoError(t, err)
	require.NoError(t, put.Send(&pb.SavesChunk{User: "user_demo_guest"}))
	cancel()

	_, err = put.CloseAndRecv()
	assert.Equal(t, codes.Canceled, status.Code(err))
}
