package station

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbCommands "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands"
	pbSession "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/commands/session"
	pbPlayer "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/session"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/domain/showcase"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// stationName is what the showcase calls its station.
const stationName = "showcase"

// maxGames bounds the games of a station's report.
const maxGames = 64

// clientBuffer is the signaling a visitor's connection may fall behind by: an offer and a few
// dozen ICE candidates.
const clientBuffer = 128

// Timeouts of the commands: preparing a session pulls nothing, but the station checks its
// game first; the others answer at once.
const (
	createTimeout  = 2 * time.Minute
	commandTimeout = 30 * time.Second
)

var (
	// ErrNoSignaling means the station's signaling stream is not open.
	ErrNoSignaling = errors.New("the station's signaling is not connected")
	errGone        = errors.New("the station is gone")
	errNoName      = status.Error(codes.InvalidArgument, "the first message names the station")
)

// Showcase is what the station's link tells the showcase.
type Showcase interface {
	StationConnected(st showcase.Station)
	StationGone(st showcase.Station)
	StationGames(games []showcase.Game)
	SessionEnded(sessionID string)
}

// Server is the station protocol's server for the showcase.
type Server struct {
	pb.UnimplementedStationNodeHubServer

	log      *slog.Logger
	showcase Showcase

	mu      sync.Mutex
	signals chan *pbWebRTC.WrtcSignalingMessage
	clients map[string]chan *pbWebRTC.WrtcSignalingMessage
}

// New is the server that gives the showcase its station.
func New(log *slog.Logger, sc Showcase) *Server {
	return &Server{
		log:      log.With(slog.String("op", "station")),
		showcase: sc,
		clients:  map[string]chan *pbWebRTC.WrtcSignalingMessage{},
	}
}

// Register registers the service on the gRPC server.
func (s *Server) Register(server *grpc.Server) {
	pb.RegisterStationNodeHubServer(server, s)
}

// RegisterStation lets the station in. The showcase runs in the circle mode: its station plays
// the games of its folder.
func (s *Server) RegisterStation(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	s.log.InfoContext(ctx, "a station registers", slog.Any("problems", req.GetHealth().GetProblems()))

	return &pb.RegisterResponse{Success: true, StationName: stationName, Mode: pb.Mode_MODE_CIRCLE}, nil
}

// StreamData is the station's command stream: the showcase's commands go out, the station's
// answers, games and ended sessions come in.
func (s *Server) StreamData(stream pb.StationNodeHub_StreamDataServer) error {
	ctx := stream.Context()

	first, err := stream.Recv()
	if err != nil {
		return quiet(err)
	}

	if first.GetStationName() == "" {
		return errNoName
	}

	l := newLink()
	s.showcase.StationConnected(l)

	defer func() {
		l.close()
		s.showcase.StationGone(l)
	}()

	sendErr := make(chan error, 1)

	go func() { sendErr <- l.send(ctx, stream) }()

	recvErr := make(chan error, 1)

	go func() {
		s.take(ctx, first)

		for {
			msg, rErr := stream.Recv()
			if rErr != nil {
				recvErr <- rErr
				return
			}

			if resp := msg.GetCommandResponse(); resp != nil {
				l.answer(resp)
				continue
			}

			s.take(ctx, msg)
		}
	}()

	select {
	case err = <-recvErr:
	case err = <-sendErr: //coverage:ignore a broken stream is seen by Recv first
	}

	return quiet(err)
}

// quiet is a stream's end as its handler returns it: the station closing its side is no error.
func quiet(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}

	return err
}

// take passes on what the station reported.
func (s *Server) take(ctx context.Context, msg *pb.StationMessage) {
	task := msg.GetStationTaskData()

	switch {
	case task.GetGamesWithHash() != nil:
		reported := task.GetGamesWithHash().GetGames()
		if len(reported) > maxGames {
			reported = reported[:maxGames]
		}

		games := make([]showcase.Game, 0, len(reported))
		for _, g := range reported {
			games = append(games, showcase.Game{ID: g.GetId(), Name: g.GetName(), Folder: g.GetFolder()})
		}

		s.log.InfoContext(ctx, "the station reported its games", slog.Int("games", len(games)))
		s.showcase.StationGames(games)
	case task.GetSessionEnded() != nil:
		s.showcase.SessionEnded(task.GetSessionEnded().GetSessionId())
	}
}

// StreamSignalingWebRTC is the station's signaling stream: what the station sends goes to the
// connection of the session it names, and the visitor's messages come back on it. The sender
// stops before the handler returns: gRPC allows no Send after it.
func (s *Server) StreamSignalingWebRTC(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error {
	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()

	first, err := stream.Recv()
	if err != nil {
		return quiet(err)
	}

	if first.GetStationName() == "" {
		return errNoName
	}

	out := make(chan *pbWebRTC.WrtcSignalingMessage, clientBuffer)

	s.mu.Lock()
	s.signals = out
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		if s.signals == out {
			s.signals = nil
		}
		s.mu.Unlock()
	}()

	sendErr := make(chan error, 1)

	var sending sync.WaitGroup

	sending.Go(func() {
		for {
			select {
			case <-ctx.Done():
				sendErr <- ctx.Err()
				return
			case msg := <-out:
				if sErr := stream.Send(msg); sErr != nil { //coverage:ignore a broken stream is seen by Recv first
					sendErr <- sErr
					return
				}
			}
		}
	})

	recvErr := make(chan error, 1)

	go func() {
		for {
			msg, rErr := stream.Recv()
			if rErr != nil {
				recvErr <- rErr
				return
			}

			s.toClient(msg)
		}
	}()

	select {
	case err = <-recvErr:
	case err = <-sendErr: //coverage:ignore a broken stream is seen by Recv first
	}

	cancel()
	sending.Wait()

	return quiet(err)
}

// Attach opens the way for the station's signaling of a session to its visitor's connection;
// false while another connection holds it. The channel closes when the session ends (Close).
func (s *Server) Attach(sessionID string) (<-chan *pbWebRTC.WrtcSignalingMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.clients[sessionID]; ok {
		return nil, false
	}

	ch := make(chan *pbWebRTC.WrtcSignalingMessage, clientBuffer)
	s.clients[sessionID] = ch

	return ch, true
}

// Detach closes the way to a connection that left; ch is the one Attach gave it.
func (s *Server) Detach(sessionID string, ch <-chan *pbWebRTC.WrtcSignalingMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cur, ok := s.clients[sessionID]; ok && cur == ch {
		close(cur)
		delete(s.clients, sessionID)
	}
}

// Close closes the connection of an ended session.
func (s *Server) Close(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ch, ok := s.clients[sessionID]; ok {
		close(ch)
		delete(s.clients, sessionID)
	}
}

// ToStation passes a visitor's signaling message to the station.
func (s *Server) ToStation(ctx context.Context, msg *pbWebRTC.WrtcSignalingMessage) error {
	s.mu.Lock()
	out := s.signals
	s.mu.Unlock()

	if out == nil {
		return ErrNoSignaling
	}

	select {
	case out <- msg:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// toClient passes the station's message to its session's connection; one that fell too far
// behind loses it, as a lost packet.
func (s *Server) toClient(msg *pbWebRTC.WrtcSignalingMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ch, ok := s.clients[msg.GetSessionId()]
	if !ok {
		return
	}

	select {
	case ch <- msg:
	default:
		s.log.Warn("a visitor's connection fell behind, a signaling message dropped", slog.String("session_id", msg.GetSessionId()))
	}
}

// PutSaves reads a visitor's data and throws it away: the showcase keeps nothing of them.
func (s *Server) PutSaves(stream pb.StationNodeHub_PutSavesServer) error {
	for {
		if _, err := stream.Recv(); err != nil {
			if errors.Is(err, io.EOF) {
				return stream.SendAndClose(&pb.SavesStored{Version: 1})
			}

			return err //coverage:ignore an upload the station breaks off, its stream gone with it
		}
	}
}

// GetSaves has nothing for a visitor: every session starts clean.
func (s *Server) GetSaves(req *pb.SavesRequest, stream pb.StationNodeHub_GetSavesServer) error {
	return stream.Send(&pb.SavesChunk{User: req.GetUser(), UpToDate: true})
}

// PutSessionReport logs a failed session: the showcase has no owner's panel.
func (s *Server) PutSessionReport(ctx context.Context, req *pb.SessionReport) (*pb.SessionReportStored, error) {
	s.log.WarnContext(ctx, "a showcase session failed",
		slog.String("session_id", req.GetSessionId()), slog.String("reason", req.GetReason()),
		slog.String("detail", req.GetDetail()), slog.Int("exit_code", int(req.GetExitCode())))

	return &pb.SessionReportStored{}, nil
}

// link is one command stream of the station: the showcase's Station while it is open.
type link struct {
	out  chan *pb.HubMessage
	done chan struct{}
	once sync.Once

	mu      sync.Mutex
	pending map[string]chan *pbCommands.CommandResponse
}

func newLink() *link {
	return &link{
		out:     make(chan *pb.HubMessage),
		done:    make(chan struct{}),
		pending: map[string]chan *pbCommands.CommandResponse{},
	}
}

func (l *link) close() {
	l.once.Do(func() { close(l.done) })
}

// send writes the commands to the stream until it or the link ends.
func (l *link) send(ctx context.Context, stream pb.StationNodeHub_StreamDataServer) error {
	for {
		select {
		case <-ctx.Done(): //coverage:ignore the stream's end closes the link too, either is taken
			return ctx.Err()
		case <-l.done:
			return nil
		case msg := <-l.out:
			if err := stream.Send(msg); err != nil { //coverage:ignore a broken stream is seen by Recv first
				return err
			}
		}
	}
}

// answer hands the station's answer to the command that waits for it.
func (l *link) answer(resp *pbCommands.CommandResponse) {
	l.mu.Lock()
	ch, ok := l.pending[resp.GetTaskId()]
	delete(l.pending, resp.GetTaskId())
	l.mu.Unlock()

	if ok {
		ch <- resp
	}
}

// Command sends cmd to the station and waits for its answer.
func (l *link) Command(ctx context.Context, cmd showcase.Command) error {
	timeout := commandTimeout
	if cmd.Kind == showcase.CommandCreate {
		timeout = createTimeout
	}

	return l.command(ctx, cmd, timeout)
}

func (l *link) command(ctx context.Context, cmd showcase.Command, timeout time.Duration) error {
	msg := toProto(cmd, timeout)
	id := msg.GetTaskId()
	answer := make(chan *pbCommands.CommandResponse, 1)

	l.mu.Lock()
	l.pending[id] = answer
	l.mu.Unlock()

	defer func() {
		l.mu.Lock()
		delete(l.pending, id)
		l.mu.Unlock()
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case l.out <- &pb.HubMessage{Payload: &pb.HubMessage_Command{Command: msg}}:
	case <-l.done:
		return errGone
	case <-ctx.Done():
		return ctx.Err()
	}

	select {
	case resp := <-answer:
		if resp.GetStatus() != pbCommands.CommandStatus_COMMAND_STATUS_COMPLETED {
			return fmt.Errorf("the station answered %s: %s", resp.GetStatus(), resp.GetErrorMessage())
		}

		return nil
	case <-l.done:
		return errGone
	case <-timer.C:
		return fmt.Errorf("the station did not answer in %s", timeout)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func toProto(cmd showcase.Command, timeout time.Duration) *pbCommands.CommandMessage {
	msg := &pbCommands.CommandMessage{
		TaskId:         uuid.NewString(),
		Priority:       5,
		TimeoutSeconds: int64(timeout / time.Second),
	}

	switch cmd.Kind {
	case showcase.CommandCreate:
		msg.Command = &pbCommands.CommandMessage_CreatePlaySession{CreatePlaySession: &pbSession.CreatePlaySession{
			GameId: cmd.GameID, GameName: cmd.GameName, Username: cmd.Username, SessionId: cmd.SessionID,
			PlayerEnv: &pbPlayer.PlayerEnv{
				Platform:      pbPlayer.Platform(cmd.Env.Platform),
				InputType:     pbPlayer.Input(cmd.Env.InputType),
				DisplayWidth:  cmd.Env.DisplayWidth,
				DisplayHeight: cmd.Env.DisplayHeight,
				InputVendor:   cmd.Env.InputVendor,
				InputProduct:  cmd.Env.InputProduct,
			},
		}}
	case showcase.CommandStart:
		msg.Command = &pbCommands.CommandMessage_StartPlaySession{StartPlaySession: &pbSession.StartPlaySession{SessionId: cmd.SessionID}}
	case showcase.CommandPause:
		msg.Command = &pbCommands.CommandMessage_PausePlaySession{PausePlaySession: &pbSession.PausePlaySession{SessionId: cmd.SessionID}}
	default:
		msg.Command = &pbCommands.CommandMessage_StopPlaySession{StopPlaySession: &pbSession.StopPlaySession{SessionId: cmd.SessionID}}
	}

	return msg
}
