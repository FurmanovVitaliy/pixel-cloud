package link

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
)

// scriptedHub is a hub whose registration answers and streams a test scripts.
type scriptedHub struct {
	pb.UnimplementedStationNodeHubServer

	mu        sync.Mutex
	register  func(n int) (*pb.RegisterResponse, error)
	registers int
	requests  []*pb.RegisterRequest
	data      func(stream pb.StationNodeHub_StreamDataServer) error
	signaling func(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error
}

func (h *scriptedHub) RegisterStation(_ context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	h.mu.Lock()
	h.registers++
	n := h.registers
	h.requests = append(h.requests, req)
	register := h.register
	h.mu.Unlock()

	if register == nil {
		return &pb.RegisterResponse{Success: true, StationName: "station-1"}, nil
	}

	return register(n)
}

func (h *scriptedHub) StreamData(stream pb.StationNodeHub_StreamDataServer) error {
	if h.data == nil {
		<-stream.Context().Done()
		return nil
	}

	return h.data(stream)
}

func (h *scriptedHub) StreamSignalingWebRTC(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error {
	if h.signaling == nil {
		<-stream.Context().Done()
		return nil
	}

	return h.signaling(stream)
}

func (h *scriptedHub) registered() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.registers
}

// dialHub serves hub on bufconn and gives the station's connection to it.
func dialHub(t *testing.T, hub *scriptedHub) *grpc.ClientConn {
	t.Helper()

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	pb.RegisterStationNodeHubServer(srv, hub)

	go func() { _ = srv.Serve(lis) }()

	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func newLink(conn *grpc.ClientConn) *Interlink {
	return NewInterlinkService(slog.New(slog.DiscardHandler), conn, &Config{
		MaxRetries: 3, RetryInterval: time.Millisecond, SendTimeout: time.Second, MaxBackoff: 20 * time.Millisecond,
	})
}

// queues are the station's side of a running link.
type queues struct {
	tasks     chan *Task
	commands  chan *Command
	responses chan *CommandResponse
	signalOut chan *WrtcSignalMessage
	signalIn  chan *WrtcSignalMessage
}

func runLink(t *testing.T, l *Interlink) (queues, context.CancelFunc) {
	t.Helper()

	q := queues{
		tasks: make(chan *Task), commands: make(chan *Command), responses: make(chan *CommandResponse),
		signalOut: make(chan *WrtcSignalMessage), signalIn: make(chan *WrtcSignalMessage),
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.Start(ctx, q.tasks, q.commands, q.responses, q.signalOut, q.signalIn)

	t.Cleanup(func() {
		cancel()
		l.Wait()
	})

	return q, cancel
}

// Registration tells the hub the station's place and health; the hub's name and mode come back.
// A refusal for good is not asked again, a hub that keeps rejecting or failing is asked up to the
// limit.
func TestRegisterStation(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		register func(n int) (*pb.RegisterResponse, error)
		asks     int
		err      bool
	}{
		"accepted":           {register: nil, asks: 1},
		"accepted at last":   {register: func(n int) (*pb.RegisterResponse, error) { return failUntil(n, 2) }, asks: 2},
		"refused for good":   {register: func(int) (*pb.RegisterResponse, error) { return nil, status.Error(codes.PermissionDenied, "no") }, asks: 1, err: true},
		"rejected each time": {register: func(int) (*pb.RegisterResponse, error) { return &pb.RegisterResponse{}, nil }, asks: 3, err: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			hub := &scriptedHub{register: tc.register}
			l := newLink(dialHub(t, hub))
			l.HealthFrom(func() Health { return Health{Versions: map[string]string{"station": "1"}, Problems: []string{"p"}} })

			got, err := l.RegisterStation(context.Background(), Location{City: "Poznan"})

			assert.Equal(t, tc.asks, hub.registered())

			if tc.err {
				require.ErrorIs(t, err, ErrStationRegistrationFailed)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, "station-1", got)
			assert.Equal(t, "station-1", l.Name())
			assert.Equal(t, "Poznan", hub.requests[0].GetGeoData().GetCity())
			assert.Equal(t, []string{"p"}, hub.requests[0].GetHealth().GetProblems())
		})
	}
}

func failUntil(n, ok int) (*pb.RegisterResponse, error) {
	if n < ok {
		return nil, status.Error(codes.Unavailable, "restarting")
	}

	return &pb.RegisterResponse{Success: true, StationName: "station-1"}, nil
}

// The link carries the station's reports and answers out, the hub's commands in, and signaling
// both ways under the station's name; a hub message of no kind is passed over.
func TestLink_CarriesBothWays(t *testing.T) {
	t.Parallel()

	fromStation := make(chan *pb.StationMessage, 10)
	signals := make(chan *pbWebRTC.WrtcSignalingMessage, 10)
	hub := &scriptedHub{
		data: func(stream pb.StationNodeHub_StreamDataServer) error {
			_, _ = stream.Recv() // handshake
			_ = stream.Send(&pb.HubMessage{})
			_ = stream.Send(&pb.HubMessage{Payload: &pb.HubMessage_Command{}})
			_ = stream.Send(&pb.HubMessage{Payload: &pb.HubMessage_Command{Command: &pbCommands.CommandMessage{TaskId: "t1"}}})

			for {
				msg, err := stream.Recv()
				if err != nil {
					return nil //nolint:nilerr // the station closed the stream: the hub's side ends cleanly
				}

				fromStation <- msg
			}
		},
		signaling: func(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error {
			_, _ = stream.Recv() // handshake
			_ = stream.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: "s", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER})

			for {
				msg, err := stream.Recv()
				if err != nil {
					return nil //nolint:nilerr // the station closed the stream: the hub's side ends cleanly
				}

				signals <- msg
			}
		},
	}
	l := newLink(dialHub(t, hub))
	_, err := l.RegisterStation(context.Background(), Location{})
	require.NoError(t, err)

	q, _ := runLink(t, l)

	assert.Empty(t, (<-q.commands).CommandType, "a command without its body comes in empty")
	assert.Equal(t, "t1", (<-q.commands).ID)
	assert.Equal(t, "s", (<-q.signalIn).SessionID)

	q.tasks <- &Task{Payload: &SessionEndedPayload{SessionID: "s"}}

	q.responses <- &CommandResponse{ID: "t1", Status: CommandStatusCompleted}

	q.signalOut <- &WrtcSignalMessage{SessionID: "s", MessageType: WrtcSignalMessageTypeOffer, Payload: "v=0"}

	task, answer := <-fromStation, <-fromStation
	if task.GetCommandResponse() != nil {
		task, answer = answer, task
	}

	assert.Equal(t, "s", task.GetStationTaskData().GetSessionEnded().GetSessionId())
	assert.Equal(t, "t1", answer.GetCommandResponse().GetTaskId())
	assert.Equal(t, "station-1", answer.GetStationName())

	offer := <-signals
	assert.Equal(t, "station-1", offer.GetStationName())
	assert.Equal(t, "v=0", offer.GetSessionDescription().GetSdp())
}

// A message the station does not take in time is dropped and the next is read; a stopping station
// stops waiting for it.
func TestLink_AStationThatDoesNotTake(t *testing.T) {
	t.Parallel()

	for _, wait := range []time.Duration{time.Millisecond, time.Hour} {
		sent := make(chan struct{}, 4)
		hub := &scriptedHub{
			data: func(stream pb.StationNodeHub_StreamDataServer) error {
				_, _ = stream.Recv()
				for _, id := range []string{"t1", "t2"} {
					_ = stream.Send(&pb.HubMessage{Payload: &pb.HubMessage_Command{Command: &pbCommands.CommandMessage{TaskId: id}}})
				}

				sent <- struct{}{}

				<-stream.Context().Done()

				return nil
			},
			signaling: func(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error {
				_, _ = stream.Recv()
				for range 2 {
					_ = stream.Send(&pbWebRTC.WrtcSignalingMessage{SessionId: "s", MessageType: pbWebRTC.WebRTCMessageType_MESSAGE_TYPE_ANSWER})
				}

				sent <- struct{}{}

				<-stream.Context().Done()

				return nil
			},
		}
		l := newLink(dialHub(t, hub))
		l.routeWait = wait
		_, err := l.RegisterStation(context.Background(), Location{})
		require.NoError(t, err)

		_, cancel := runLink(t, l)

		<-sent
		<-sent
		time.Sleep(100 * time.Millisecond) // a short wait drops both; a long one waits on the first
		cancel()
		l.Wait()
	}
}

// A stream the hub ends with a failure is opened again after a backoff; a hub that no longer
// knows the station has it registered again, and the signaling stream tries again soon.
func TestLink_StreamsOpenAgain(t *testing.T) {
	t.Parallel()

	var (
		mu              sync.Mutex
		data, signaling int
	)

	hub := &scriptedHub{
		data: func(stream pb.StationNodeHub_StreamDataServer) error {
			mu.Lock()
			data++
			n := data
			mu.Unlock()

			_, _ = stream.Recv()

			switch n {
			case 1:
				return status.Error(codes.Unavailable, "dropped")
			case 2:
				return status.Error(codes.NotFound, "who are you")
			}

			<-stream.Context().Done()

			return nil
		},
		signaling: func(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error {
			mu.Lock()
			signaling++
			n := signaling
			mu.Unlock()

			_, _ = stream.Recv()

			switch n {
			case 1:
				return status.Error(codes.NotFound, "not yet")
			case 2:
				return status.Error(codes.Unavailable, "dropped")
			}

			<-stream.Context().Done()

			return nil
		},
	}
	l := newLink(dialHub(t, hub))
	_, err := l.RegisterStation(context.Background(), Location{})
	require.NoError(t, err)

	runLink(t, l)

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()

		return data >= 3 && signaling >= 3
	}, 10*time.Second, 10*time.Millisecond)
	assert.Equal(t, 2, hub.registered(), "registered again for the hub that forgot it")
}

// A hub that cannot be reached keeps the link trying until the station stops; a registration
// again that fails is a stream that ends like any other.
func TestLink_AHubThatIsGone(t *testing.T) {
	t.Parallel()

	hub := &scriptedHub{
		register: func(n int) (*pb.RegisterResponse, error) {
			if n > 1 {
				return nil, status.Error(codes.PermissionDenied, "banned")
			}

			return &pb.RegisterResponse{Success: true, StationName: "station-1"}, nil
		},
		data: func(stream pb.StationNodeHub_StreamDataServer) error {
			_, _ = stream.Recv()
			return status.Error(codes.NotFound, "who are you")
		},
	}
	conn := dialHub(t, hub)
	l := newLink(conn)
	_, err := l.RegisterStation(context.Background(), Location{})
	require.NoError(t, err)

	_, cancel := runLink(t, l)

	require.Eventually(t, func() bool { return hub.registered() >= 2 }, 5*time.Second, 10*time.Millisecond)

	cancel()
	l.Wait()
}

// A connection the station closed opens no stream; the link keeps trying until it stops.
func TestLink_AClosedConnection(t *testing.T) {
	t.Parallel()

	conn := dialHub(t, &scriptedHub{})
	require.NoError(t, conn.Close())

	_, cancel := runLink(t, newLink(conn))

	time.Sleep(30 * time.Millisecond)
	cancel()
}

// retry tries a send again while it fails for a reason worth it, and stops at one that is not or
// at the station's stop.
func TestRetry(t *testing.T) {
	t.Parallel()

	l := newLink(nil)
	calls := 0

	err := l.retry(context.Background(), 2, func() error {
		calls++
		return errors.New("io: broken")
	})
	require.Error(t, err)
	assert.Equal(t, 2, calls)

	calls = 0
	err = l.retry(context.Background(), 3, func() error {
		calls++
		return status.Error(codes.InvalidArgument, "no")
	})
	require.Error(t, err)
	assert.Equal(t, 1, calls)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, l.retry(ctx, 3, func() error { return errors.New("io") }), context.Canceled)
}

// isRetryableError: only the hub's refusals for good are not worth another attempt.
func TestIsRetryableError(t *testing.T) {
	t.Parallel()

	l := newLink(nil)

	for _, c := range []codes.Code{codes.Unauthenticated, codes.PermissionDenied, codes.InvalidArgument, codes.NotFound} {
		assert.False(t, l.isRetryableError(status.Error(c, "")), c)
	}

	for _, err := range []error{status.Error(codes.Unavailable, ""), status.Error(codes.Internal, ""), errors.New("io")} {
		assert.True(t, l.isRetryableError(err), err)
	}
}

// waitBackoff doubles the backoff up to its most, and gives up when the station stops.
func TestWaitBackoff(t *testing.T) {
	t.Parallel()

	log := slog.New(slog.DiscardHandler)
	backoff := time.Millisecond

	assert.True(t, waitBackoff(context.Background(), log, &backoff, 3*time.Millisecond))
	assert.Equal(t, 2*time.Millisecond, backoff)
	assert.True(t, waitBackoff(context.Background(), log, &backoff, 3*time.Millisecond))
	assert.Equal(t, 3*time.Millisecond, backoff)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	backoff = time.Hour
	assert.False(t, waitBackoff(ctx, log, &backoff, time.Hour))
}

// A permanent failure is the failure itself, and gives itself up to errors.Is; a station that
// stops while it waits to try again gives up.
func TestDoWithRetry_Wrapping(t *testing.T) {
	t.Parallel()

	base := errors.New("refused")
	p := permanent(base)
	assert.Equal(t, "refused", p.Error())
	require.ErrorIs(t, p, base)

	ctx, cancel := context.WithCancel(context.Background())
	calls := 0

	err := doWithRetry(ctx, func() error {
		calls++

		cancel()

		return errors.New("later")
	}, 3, time.Hour)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, calls)
}

// A lookup address that is not a URL fails before any request.
func TestLocate_ABadAddress(t *testing.T) {
	t.Parallel()

	_, err := Locator{LookupURL: "https://bad\x7f host/"}.Locate(context.Background())
	require.ErrorContains(t, err, "location lookup")
}
