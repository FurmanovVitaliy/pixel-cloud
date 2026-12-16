package grpcapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/gateway"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/playerkeys"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/touchlayouts"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
)

type hubSignalingAPI struct {
	pb.UnimplementedGatewayHubServer
	play   *play.Service
	places PlaceLocator
	ice    ice.Config
	// keys and saves serve the player's keys; nil keys answer Unimplemented.
	keys  *playerkeys.Service
	saves *saves.Store
	// accounts resets a password once the recovery file is checked; nil answers
	// Unimplemented.
	accounts RecoveryAccounts
	// decoyKey makes the decoy answers of RecoveryChallenge stable for an email.
	decoyKey []byte
	// keyChanges bounds the changes of each player's keys; nil bounds none.
	keyChanges play.CallLimit
	// touch keeps the players' touch gamepad layouts; nil answers Unimplemented.
	touch *touchlayouts.Store
}

// WithKeyLimit bounds how often each player may change their keys.
func (h *hubSignalingAPI) WithKeyLimit(changes play.CallLimit) *hubSignalingAPI {
	h.keyChanges = changes
	return h
}

// WithPlayerKeys makes the api serve the player's devices and the keys of their copies.
func (h *hubSignalingAPI) WithPlayerKeys(keys *playerkeys.Service, store *saves.Store) *hubSignalingAPI {
	h.keys, h.saves = keys, store
	return h
}

// PlaceLocator places an IP address on the map; ok is false when the place is unknown.
type PlaceLocator interface {
	Locate(ip string) (lat, lon float64, ok bool)
}

// NewHubSignalingAPI creates a hub signaling api.
func NewHubSignalingAPI(playSvc *play.Service, places PlaceLocator, iceConfig ice.Config) *hubSignalingAPI { //nolint:revive // the app sets WithPlayerKeys on it
	return &hubSignalingAPI{
		play:   playSvc,
		places: places,
		ice:    iceConfig,
	}
}

func (h *hubSignalingAPI) Register(server *grpc.Server) {
	pb.RegisterGatewayHubServer(server, h)
}

func (h *hubSignalingAPI) BindPlayer(ctx context.Context, req *pb.BindPlayerRequest) (*pb.BindPlayerResponse, error) {
	if err := req.Validate(); err != nil {
		// A stranger is told to log in, whatever they sent.
		if _, authErr := h.play.VerifyPlayer(ctx, playerCredentials(ctx)); authErr != nil {
			if refused := authError(authErr); refused != nil {
				return nil, refused
			}

			return nil, ErrInternal.WithGRPCCode(codes.Internal)
		}

		return nil, apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	}
	// The station nearest to the player goes first; an unknown place leaves (0,0),
	// and the hub picks by load alone.
	lat, lon, _ := h.places.Locate(playerIP(ctx))
	input := ToBindPlayerInputDTO(req, lat, lon)
	input.Credentials = playerCredentials(ctx)

	sessionID, err := h.play.BindPlayer(ctx, input)
	if err != nil {
		return nil, bindError(err)
	}

	return &pb.BindPlayerResponse{
		Success:   true,
		SessionId: sessionID,
	}, nil
}

// IceServers gives a logged-in player the servers for a connection to a station; the
// relay's password is the player's own.
func (h *hubSignalingAPI) IceServers(ctx context.Context, _ *pb.IceServersRequest) (*pb.IceServersResponse, error) {
	player, err := h.play.VerifyPlayer(ctx, playerCredentials(ctx))
	if err != nil {
		if refused := authError(err); refused != nil {
			return nil, refused
		}

		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	servers := h.ice.Servers(player.DirectoryName(), time.Now())

	out := make([]*pb.IceServer, 0, len(servers))
	for _, s := range servers {
		out = append(out, &pb.IceServer{Urls: s.URLs, Username: s.Username, Credential: s.Credential})
	}

	return &pb.IceServersResponse{IceServers: out}, nil
}

// StreamSignalingWebRTC handles bidirectional WebRTC signaling stream for client
// One client stream handles one session.
func (h *hubSignalingAPI) StreamSignalingWebRTC(stream pb.GatewayHub_StreamSignalingWebRTCServer) error {
	ctx := stream.Context()
	log := slog.Default().With(slog.String("op", "hubSignalingApi.StreamSignalingWebRTC"))

	// First message must contain session_id for identification
	firstMsg, err := stream.Recv()
	if err != nil {
		log.Error("failed to receive initial message from client", slog.Any("error", err))
		return apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Internal)
	}

	sessionID := firstMsg.GetSessionId()
	if sessionID == "" {
		log.Error("missing session_id in initial message")
		return ErrInvalidRequest.AddFields(apperror.ErrorFields{"session_id": "missing"}).WithGRPCCode(codes.InvalidArgument)
	}

	log = log.With(slog.String("session_id", sessionID))
	log.Info("client signaling stream connected")

	// Attach the client and let the station start a new stream; its offer comes back
	// through the session.
	signalingSession, err := h.play.ConnectPlayer(ctx, sessionID, playerCredentials(ctx))
	if err != nil {
		log.Log(ctx, connectLevel(err), "failed to connect player to signaling session", slog.Any("error", err))

		return connectPlayerError(err)
	}

	defer func() {
		// The session stays for the player to come back; the station pauses it.
		h.play.DisconnectPlayer(context.WithoutCancel(ctx), sessionID)
		log.Info("client signaling stream closed")
	}()

	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()

	errCh := make(chan error, 2)

	// Goroutine 1: Client → Hub → Station (read from gRPC, route to station)
	go func() {
		defer func() {
			if r := recover(); r != nil { //coverage:ignore panic recovery guard
				log.Error("panic in client receive goroutine", slog.Any("panic", r))
			}
		}()

		errCh <- h.clientToStation(streamCtx, log, stream, firstMsg, sessionID)
	}()

	// Goroutine 2: Station → Hub → Client (read from session channel, write to gRPC)
	go func() {
		defer func() {
			if r := recover(); r != nil { //coverage:ignore panic recovery guard
				log.Error("panic in client send goroutine", slog.Any("panic", r))
			}
		}()

		errCh <- stationToClient(streamCtx, log, stream, signalingSession)
	}()

	// Wait for first error or completion
	err = <-errCh
	log.Info("client signaling stream ended", endAttrs(err)...)

	return err
}

// connectLevel is the level a refused connection is logged at: a session no longer there is what a
// page meets when it connects again just after its game ended (the player switched games), not a
// failure of the hub.
func connectLevel(err error) slog.Level {
	if errors.Is(err, play.ErrPlaySessionNotFound) {
		return slog.LevelWarn
	}

	return slog.LevelError
}

// connectPlayerError is the gRPC error of a failed ConnectPlayer.
func connectPlayerError(err error) error {
	if refused := authError(err); refused != nil {
		return refused
	}

	switch {
	case errors.Is(err, context.Canceled):
		return apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.Canceled)
	case errors.Is(err, play.ErrPlayerAlreadyConnected):
		return apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.FailedPrecondition)
	case errors.Is(err, play.ErrPlaySessionNotFound):
		return apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.NotFound)
	default:
		return apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Unavailable)
	}
}

// clientToStation routes the client's messages to the station until the client's stream
// ends.
func (h *hubSignalingAPI) clientToStation(ctx context.Context, log *slog.Logger, stream pb.GatewayHub_StreamSignalingWebRTCServer, firstMsg *pbWebRTC.WrtcSignalingMessage, sessionID string) error {
	// The first message is the handshake; it reaches the station only if it also
	// carries an answer or a candidate.
	if firstMsg.GetSessionDescription() != nil || firstMsg.GetIceCandidate() != nil {
		messageDTO := ToWebRTCSignalingMessage(firstMsg)
		if routeErr := h.play.RouteSignalingMessageToStation(ctx, &messageDTO); routeErr != nil {
			log.ErrorContext(ctx, "failed to route first message to station", slog.Any("error", routeErr))
		} else {
			log.DebugContext(ctx, "routed first message from client to station",
				slog.String("msg_type", firstMsg.MessageType.String()))
		}
	}

	// Continue reading subsequent messages
	for {
		msg, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			// The player closed the stream: an end, not a failure.
			return nil
		}

		if recvErr != nil {
			log.DebugContext(ctx, "client stream receive error", slog.Any("error", recvErr))

			return recvErr
		}

		if msg == nil {
			log.WarnContext(ctx, "received nil message from client")
			continue
		}

		// Ensure session_id is set (client might omit it after first message)
		if msg.SessionId == "" {
			msg.SessionId = sessionID
		}

		// Convert protobuf to domain model
		messageDTO := ToWebRTCSignalingMessage(msg)

		// Route message to station
		if routeErr := h.play.RouteSignalingMessageToStation(ctx, &messageDTO); routeErr != nil {
			log.ErrorContext(ctx, "failed to route message to station", slog.Any("error", routeErr))
			continue
		}

		log.DebugContext(ctx, "routed message from client to station",
			slog.String("msg_type", msg.MessageType.String()))
	}
}

// stationToClient passes the station's messages to the client until the session's channel
// closes, a send fails or ctx is done.
func stationToClient(ctx context.Context, log *slog.Logger, stream pb.GatewayHub_StreamSignalingWebRTCServer, signalingSession *play.WebRTCSignalingStream) error {
	for {
		select {
		case msg, ok := <-signalingSession.StationToClientCh:
			if !ok {
				log.DebugContext(ctx, "station to client channel closed")

				return nil
			}

			if msg == nil {
				continue
			}

			// Convert domain to protobuf
			protoMsg := FromWebRTCSignalingMessage(msg)

			// Send to client
			if sendErr := stream.Send(protoMsg); sendErr != nil {
				log.ErrorContext(ctx, "failed to send message to client", slog.Any("error", sendErr))

				return sendErr
			}

			log.DebugContext(ctx, "sent message from station to client",
				slog.String("msg_type", string(msg.MessageType)))

		case <-ctx.Done():
			log.DebugContext(ctx, "context canceled")

			return ctx.Err()
		}
	}
}

// playerCredentials reads the player's cookies that the gateway passes on: grpc-gateway does
// it for POST /play, the WebSocket bridge for the signaling stream.
// playerIP is the player's address as the gateway saw it.
func playerIP(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}

	return gateway.ParseGatewayMetadata(md).ForwardedFor
}

func playerCredentials(ctx context.Context) play.Credentials {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return play.Credentials{}
	}

	cookies := gateway.ParseGatewayMetadata(md).GatewayCookies

	return play.Credentials{AccessToken: cookies["access_token"], SessionID: cookies["session_id"]}
}

// bindError is the client's error of a failed BindPlayer; the clients tell its refusals apart by
// their codes.
func bindError(err error) error {
	if refused := authError(err); refused != nil {
		return refused
	}

	switch {
	case errors.Is(err, play.ErrTooManyPlays):
		return tooManyRequests(err)
	case errors.Is(err, play.ErrGameNotFound):
		return ErrGameNotFound.WithGRPCCode(codes.NotFound)
	case errors.Is(err, play.ErrSteamNotLinked):
		return ErrSteamNotLinked.WithGRPCCode(codes.FailedPrecondition)
	case errors.Is(err, play.ErrSteamLibraryHidden):
		return ErrSteamLibraryHidden.WithGRPCCode(codes.FailedPrecondition)
	case errors.Is(err, play.ErrGameNotOwned):
		return ErrGameNotOwned.WithGRPCCode(codes.PermissionDenied)
	case errors.Is(err, play.ErrStationSteamNotReady):
		return ErrStationSteamNotReady.WithGRPCCode(codes.Unavailable)
	case errors.Is(err, play.ErrPlayerHasSession):
		// One session per player: the other one ends when they leave its game.
		return ErrPlayerBusy.WithGRPCCode(codes.FailedPrecondition)
	case errors.Is(err, play.ErrNoStationsAvailable),
		errors.Is(err, play.ErrNoOptimalStationsFound),
		errors.Is(err, play.ErrFailedToBindPlayerToStation):
		// Every station with the game is off, busy or refused the session.
		return ErrNoFreeStation.WithGRPCCode(codes.Unavailable)
	}

	return ErrInternal.WithGRPCCode(codes.Internal)
}

// tooManyRequests is the client's error of a refusal by a limit, with its retry_after.
func tooManyRequests(err error) error {
	refused := ErrTooManyRequests

	var limited *apperror.AppError
	if errors.As(err, &limited) && limited.Fields["retry_after"] != "" {
		refused = refused.AddFields(apperror.ErrorFields{"retry_after": limited.Fields["retry_after"]})
	}

	return apperror.Wrap(err, refused).WithGRPCCode(codes.ResourceExhausted)
}

// authError is the client's error of a failed check of the player's login: log in, not allowed,
// or auth not answering; nil for any other error.
func authError(err error) error {
	switch {
	case errors.Is(err, play.ErrUnauthenticated):
		return apperror.Wrap(err, ErrLoginRequired).WithGRPCCode(codes.Unauthenticated)
	case errors.Is(err, play.ErrForbidden):
		return apperror.Wrap(err, ErrNotAllowed).WithGRPCCode(codes.PermissionDenied)
	case errors.Is(err, play.ErrAuthUnavailable):
		return apperror.Wrap(err, ErrLoginUnchecked).WithGRPCCode(codes.Unavailable)
	}

	return nil
}
