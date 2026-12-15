package grpcapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"slices"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/playerkeys"
	sessionreports "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/reports"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

type hubStationAPI struct {
	pb.UnimplementedStationNodeHubServer
	stations *stations.Lifecycle
	play     *play.Service
	saves    *saves.Store
	// banned refuses a banned station whose peer is still on the VPS; nil lets all in.
	banned func(ctx context.Context, address string) (bool, error)
	// keys gives the wraps a player's browser gave for a sealed upload; nil takes
	// no sealed upload.
	keys *playerkeys.Service
	// reports keeps the stations' reports of failed sessions; nil refuses them.
	reports *sessionreports.Store
}

// WithPlayerKeys makes the api take uploads sealed under the player's key.
func (h *hubStationAPI) WithPlayerKeys(keys *playerkeys.Service) *hubStationAPI {
	h.keys = keys
	return h
}

// WithBanned makes the api refuse the stations at addresses banned reports.
func (h *hubStationAPI) WithBanned(banned func(ctx context.Context, address string) (bool, error)) *hubStationAPI {
	h.banned = banned
	return h
}

// NewHubStationAPI creates a hub station api.
func NewHubStationAPI(lifecycle *stations.Lifecycle, playSvc *play.Service, store *saves.Store) *hubStationAPI { //nolint:revive // the app sets WithBanned on it
	return &hubStationAPI{
		stations: lifecycle,
		play:     playSvc,
		saves:    store,
	}
}

func (h *hubStationAPI) Register(server *grpc.Server) {
	pb.RegisterStationNodeHubServer(server, h)
}

func (h *hubStationAPI) RegisterStation(ctx context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	input := ToRegisterStationRequest(req)

	input.Address = callerAddress(ctx)
	if input.Address == "" {
		return &pb.RegisterResponse{}, ErrInvalidRequest.AddFields(apperror.ErrorFields{"address": "unknown"}).WithGRPCCode(codes.InvalidArgument)
	}

	if h.banned != nil {
		// Unsure whether it is banned, the hub does not let it in.
		if banned, err := h.banned(ctx, input.Address); err != nil || banned {
			return &pb.RegisterResponse{}, ErrStationRegistrationFailed.WithGRPCCode(codes.PermissionDenied)
		}
	}

	stationName, err := h.stations.RegisterStation(ctx, input)
	if err != nil {
		return &pb.RegisterResponse{
			Success:     false,
			StationName: "",
		}, ErrStationRegistrationFailed.WithGRPCCode(codes.Internal)
	}

	return &pb.RegisterResponse{
		Success:     true,
		StationName: stationName,
		Mode:        toProtoMode(h.play.Mode()),
	}, nil
}

func (h *hubStationAPI) StreamData(stream pb.StationNodeHub_StreamDataServer) error {
	ctx := stream.Context()
	log := slog.Default().With(slog.String("op", "hubStationApi.StreamData"))

	firstMsg, err := stream.Recv()
	if err != nil {
		return apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Internal)
	}

	stationName := firstMsg.GetStationName()
	if stationName == "" {
		return ErrInvalidRequest.AddFields(apperror.ErrorFields{"station_name": stationName}).WithGRPCCode(codes.InvalidArgument)
	}

	if err := h.checkCaller(ctx, stationName); err != nil {
		return err
	}

	// The channel is never closed: command senders may still hold it. When the
	// stream ends it is detached, and its reader below stops with the stream context.
	commandCh := make(chan *stations.CommandMessage, 100)

	// Register command channel with domain layer
	if err := h.stations.SetStationCommandChannel(ctx, stationName, commandCh); err != nil { //coverage:ignore checkCaller just verified stationName
		return commandChannelError(err)
	}
	defer h.stations.ClearStationCommandChannel(stationName, commandCh)

	if err := h.stations.MarkStationConnected(ctx, stationName); err != nil {
		log.ErrorContext(ctx, "failed to mark the station connected", slog.Any("error", err))
	}

	// Create adapter for converting domain commands to protobuf
	commandWriter := NewCommandStreamWriter(stream)

	writeCtx, cancelWrite := context.WithCancel(ctx)
	writeDone := make(chan struct{})

	defer func() {
		cancelWrite()
		<-writeDone
	}()

	// Start goroutine for reading domain commands and sending via gRPC
	go func() {
		defer close(writeDone)
		defer func() { //coverage:ignore panic recovery guard
			// TODO: Add proper logging for panic recovery
			_ = recover()
		}()

		writeCommands(writeCtx, commandCh, commandWriter)
	}()

	reports, stopReports := h.applyLibraryReports(ctx, stationName)
	disconnect := func() {
		stopReports()
		// A stream whose end the hub learns late may outlive the station's new one; the
		// station is still connected then and keeps its metadata.
		if h.stations.ClearStationCommandChannel(stationName, commandCh) {
			_ = h.stations.DisconnectStation(ctx, stationName) // it logs its own failure
		}
	}

	streamErr := h.receiveStationMessages(ctx, log, stream, stationName, reports)

	disconnect()

	return streamErr
}

// commandChannelError is the gRPC error of a failed SetStationCommandChannel or
// RegisterStationForSignaling.
func commandChannelError(err error) error {
	if errors.Is(err, stations.ErrStationNotFound) {
		// Registered with a previous hub process: the station registers again.
		return apperror.Wrap(err, ErrStationNotRegistered).WithGRPCCode(codes.NotFound)
	}

	return apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Internal)
}

// writeCommands sends the station's commands until a send fails or ctx is done.
func writeCommands(ctx context.Context, commandCh <-chan *stations.CommandMessage, commandWriter stations.CommandWriter) {
	for {
		select {
		case cmd := <-commandCh:
			if cmd != nil {
				// Convert domain command to protobuf and send
				if err := commandWriter.Send(ctx, *cmd); err != nil {
					return
				}
			}
		case <-ctx.Done():
			return
		}
	}
}

// receiveStationMessages handles the station's messages until the stream ends; library
// reports go to reports.
func (h *hubStationAPI) receiveStationMessages(ctx context.Context, log *slog.Logger, stream pb.StationNodeHub_StreamDataServer, stationName string, reports func(stations.StationMessage)) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			msg, err := stream.Recv()
			if err != nil {
				return err
			}

			if msg == nil {
				log.WarnContext(ctx, "received nil message from station")
				continue
			}

			stationMsg := ToStationMessage(msg)
			if isLibraryReport(stationMsg) {
				reports(stationMsg)
				continue
			}

			if err := h.stations.ProcessStationMessage(ctx, stationName, stationMsg); err != nil {
				log.ErrorContext(ctx, "failed to process station message",
					slog.String("station_name", stationName),
					slog.Any("error", err))

				continue
			}
		}
	}
}

func isLibraryReport(msg stations.StationMessage) bool {
	return msg.MessageType == stations.StationMessageTypeTask && msg.TaskType == stations.TaskTypeGames
}

// applyLibraryReports applies the station's library reports one at a time, apart from the
// stream: naming a new game asks IGDB, which must not hold the station's answers to
// commands. A report waiting behind the one being applied is replaced by a newer one. stop
// cancels the report being applied and returns once it has stopped, so nothing is written
// for the station after it is disconnected.
func (h *hubStationAPI) applyLibraryReports(ctx context.Context, stationName string) (submit func(stations.StationMessage), stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	pending := make(chan stations.StationMessage, 1)

	done := make(chan struct{})
	go func() {
		defer close(done)

		for {
			select {
			case <-ctx.Done():
				return
			case msg := <-pending:
				if err := h.stations.ProcessStationMessage(ctx, stationName, msg); err != nil {
					slog.Default().ErrorContext(ctx, "failed to apply the station's library",
						slog.String("station_name", stationName),
						slog.Any("error", err))
				}
			}
		}
	}()

	submit = func(msg stations.StationMessage) {
		for {
			select {
			case pending <- msg:
				return
			default:
				// Drop the waiting report; the newer one replaces it.
				select {
				case <-pending:
				default: //coverage:ignore race window if worker drained pending between select attempts
				}
			}
		}
	}
	stop = func() {
		cancel()
		<-done
	}

	return submit, stop
}

// StreamSignalingWebRTC handles bidirectional WebRTC signaling stream for station
// One station stream handles multiple sessions (multiplexing).
func (h *hubStationAPI) StreamSignalingWebRTC(stream pb.StationNodeHub_StreamSignalingWebRTCServer) error {
	ctx := stream.Context()
	log := slog.Default().With(slog.String("op", "hubStationApi.StreamSignalingWebRTC"))

	// First message must contain station_name for identification
	firstMsg, err := stream.Recv()
	if err != nil {
		log.ErrorContext(ctx, "failed to receive handshake from station", slog.Any("error", err))
		return apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Internal)
	}

	stationName := firstMsg.GetStationName()
	if stationName == "" {
		log.ErrorContext(ctx, "missing station_name in handshake", slog.Any("error", ErrInvalidRequest))
		return ErrInvalidRequest.AddFields(apperror.ErrorFields{"station_name": "missing"}).WithGRPCCode(codes.InvalidArgument)
	}

	log = log.With(slog.String("station_name", stationName))
	if checkCallerErr := h.checkCaller(ctx, stationName); checkCallerErr != nil {
		log.WarnContext(ctx, "station signaling refused", slog.Any("error", checkCallerErr))
		return checkCallerErr
	}

	log.InfoContext(ctx, "station signaling stream connected")

	// Register station for signaling
	if registerErr := h.stations.RegisterStationForSignaling(ctx, stationName); registerErr != nil {
		log.ErrorContext(ctx, "failed to register station for signaling", slog.Any("error", registerErr))

		return commandChannelError(registerErr)
	}

	// Get multiplexed output channel for this station
	stationOutputCh, err := h.stations.GetStationSignalingOutputChannel(stationName)
	if err != nil { //coverage:ignore RegisterStationForSignaling just succeeded
		log.ErrorContext(ctx, "failed to get station output channel", slog.Any("error", err))
		return apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Internal)
	}

	// Create adapter for converting domain to protobuf
	signalingWriter := NewSignalingStreamWriter(stream)

	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()

	errCh := make(chan error, 2)

	// Goroutine 1: Station → Hub → Clients (read from gRPC, route to sessions)
	go func() {
		defer func() {
			if r := recover(); r != nil { //coverage:ignore panic recovery guard
				log.Error("panic in station receive goroutine", slog.Any("panic", r))
			}
		}()

		errCh <- h.stationToClients(streamCtx, log, stream, stationName)
	}()

	// Goroutine 2: Clients → Hub → Station (read from multiplexed channel, write to gRPC)
	go func() {
		defer func() {
			if r := recover(); r != nil { //coverage:ignore panic recovery guard
				log.Error("panic in station send goroutine", slog.Any("panic", r))
			}
		}()

		errCh <- clientsToStation(streamCtx, log, stationName, stationOutputCh, signalingWriter)
	}()

	// Wait for first error or completion
	err = <-errCh
	log.Info("station signaling stream closed", endAttrs(err)...)

	return err
}

// stationToClients routes the station's messages to the sessions' clients until the
// station's stream ends. The messages carry the name the stream was checked under, not the one
// they name: a station reaches only its own sessions.
func (h *hubStationAPI) stationToClients(ctx context.Context, log *slog.Logger, stream pb.StationNodeHub_StreamSignalingWebRTCServer, stationName string) error {
	for {
		msg, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			// The station closed the stream: an end, not a failure.
			return nil
		}

		if recvErr != nil {
			log.DebugContext(ctx, "station stream receive error", slog.Any("error", recvErr))

			return recvErr
		}

		if msg == nil {
			log.WarnContext(ctx, "received nil message from station")
			continue
		}

		sessionID := msg.GetSessionId()
		if sessionID == "" {
			log.WarnContext(ctx, "received message without session_id from station")
			continue
		}

		// Convert protobuf to domain model
		messageDTO := ToWebRTCSignalingMessage(msg)
		messageDTO.StationName = stationName

		// Route message to client
		if routeErr := h.play.RouteSignalingMessageToClient(ctx, &messageDTO); routeErr != nil {
			log.ErrorContext(ctx, "failed to route message to client",
				slog.String("session_id", sessionID),
				slog.Any("error", routeErr))

			continue
		}

		log.DebugContext(ctx, "routed message from station to client",
			slog.String("session_id", sessionID),
			slog.String("msg_type", msg.MessageType.String()))
	}
}

// clientsToStation passes the clients' messages to the station until its output channel
// closes, a send fails or ctx is done.
func clientsToStation(ctx context.Context, log *slog.Logger, stationName string, stationOutputCh <-chan *stations.WebRTCSignalingMessage, signalingWriter stations.SignalingWriter) error {
	for {
		select {
		case signalingMsg, ok := <-stationOutputCh:
			if !ok {
				log.DebugContext(ctx, "station output channel closed")

				return nil
			}

			if signalingMsg != nil {
				// Ensure station name is set
				if signalingMsg.StationName == "" {
					signalingMsg.StationName = stationName
				}

				// Convert domain to protobuf and send
				if sendErr := signalingWriter.Send(ctx, *signalingMsg); sendErr != nil {
					log.ErrorContext(ctx, "failed to send message to station", slog.Any("error", sendErr))

					return sendErr
				}

				log.DebugContext(ctx, "sent message from client to station",
					slog.String("session_id", signalingMsg.SessionID),
					slog.String("msg_type", string(signalingMsg.MessageType)))
			}

		case <-ctx.Done():
			log.DebugContext(ctx, "context canceled")

			return ctx.Err()
		}
	}
}

// savesChunkSize is the size of the pieces a copy of saves is streamed in.
const savesChunkSize = 256 << 10

// PutSaves stores the copy of a player's data a station streams.
func (h *hubStationAPI) PutSaves(stream pb.StationNodeHub_PutSavesServer) error {
	first, err := stream.Recv()
	if err != nil {
		return apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	}

	if !h.savesAllowed(stream.Context(), first.GetUser()) {
		return ErrSavesForbidden.WithGRPCCode(codes.PermissionDenied)
	}

	keys, err := h.uploadKeys(stream.Context(), first)
	if err != nil {
		return err
	}

	pr, pw := io.Pipe()
	go func() {
		if _, writeErr := pw.Write(first.GetData()); writeErr != nil {
			return
		}

		for {
			chunk, recvErr := stream.Recv()
			if errors.Is(recvErr, io.EOF) {
				_ = pw.Close()
				return
			}

			if recvErr != nil {
				pw.CloseWithError(recvErr)
				return
			}

			if _, writeErr := pw.Write(chunk.GetData()); writeErr != nil {
				return
			}
		}
	}()

	version, err := h.saves.PutSealed(first.GetUser(), pr, keys)
	_ = pr.CloseWithError(io.ErrClosedPipe) // stops the reader goroutine if Put gave up early

	if err != nil {
		return savesError(err)
	}

	if err := h.dropRevokedWraps(stream.Context(), first.GetUser(), keys); err != nil { //coverage:ignore Redis and writable saves dir just succeeded
		return savesError(err)
	}
	// The owner may have deleted the player's copy while it was checked and stored: what this
	// upload brought back goes as well. Only a deletion does that, never a grant
	// that ran out during the upload.
	if h.play.SavesForgotten(stream.Context(), first.GetUser()) { //coverage:ignore race window if player was forgotten mid-upload
		if err := h.saves.Delete(first.GetUser()); err != nil { //coverage:ignore saves.Store.Delete ignores ErrNotExist
			return savesError(err)
		}

		return ErrSavesForbidden.WithGRPCCode(codes.PermissionDenied)
	}

	return stream.SendAndClose(&pb.SavesStored{Version: version})
}

// dropRevokedWraps takes off the stored copy the wraps of devices revoked while it was uploaded:
// the revocation took them off the copies it found, not this one.
func (h *hubStationAPI) dropRevokedWraps(ctx context.Context, user string, keys *saves.ArchiveKeys) error {
	if keys == nil {
		return nil
	}

	devices, err := h.keys.Devices(ctx, user)
	if err != nil {
		return err
	}

	for id := range keys.Wraps {
		if !slices.ContainsFunc(devices, func(d playerkeys.Device) bool { return d.ID == id }) {
			if err := h.saves.RemoveWrap(user, id); err != nil { //coverage:ignore RemoveWrap in writable dir after PutSealed just succeeded
				return err
			}
		}
	}

	return nil
}

// uploadKeys gives a sealed upload the wraps the player's browser gave for its version; nil for
// a plain upload. A sealed upload without them is refused: nothing could open it; so is a plain
// upload of a player who has keys: it would put their data back in the open.
func (h *hubStationAPI) uploadKeys(ctx context.Context, first *pb.SavesChunk) (*saves.ArchiveKeys, error) {
	v := first.GetArchiveVersion()
	if v == 0 {
		if h.keys == nil {
			return nil, nil //nolint:nilnil // a plain upload has no keys
		}

		devices, err := h.keys.Devices(ctx, first.GetUser())
		if err != nil {
			return nil, apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Internal)
		}

		if len(devices) > 0 {
			return nil, ErrSavesNotSealed.WithGRPCCode(codes.FailedPrecondition)
		}

		return nil, nil //nolint:nilnil // a plain upload has no keys
	}

	if h.keys == nil {
		return nil, ErrSavesNotSealable.WithGRPCCode(codes.FailedPrecondition)
	}

	wraps, err := h.keys.Pending(ctx, first.GetUser(), v)
	if err != nil {
		return nil, apperror.Wrap(err, ErrSavesNotSealable).WithGRPCCode(codes.FailedPrecondition)
	}

	return &saves.ArchiveKeys{ArchiveVersion: v, Wraps: wraps}, nil
}

// GetSaves streams the newest copy of a player's data, unless the station has it already.
func (h *hubStationAPI) GetSaves(req *pb.SavesRequest, stream pb.StationNodeHub_GetSavesServer) error {
	if !h.savesAllowed(stream.Context(), req.GetUser()) {
		return ErrSavesForbidden.WithGRPCCode(codes.PermissionDenied)
	}

	version, keys, f, err := h.saves.OpenSealed(req.GetUser())
	if errors.Is(err, saves.ErrNoSaves) {
		return stream.Send(&pb.SavesChunk{UpToDate: true})
	}

	if err != nil {
		return savesError(err)
	}

	defer func() { _ = f.Close() }()

	if version <= req.GetHaveVersion() {
		return stream.Send(&pb.SavesChunk{UpToDate: true, Version: version})
	}

	buf := make([]byte, savesChunkSize)
	first := true

	for {
		n, err := f.Read(buf)
		if n > 0 || first {
			chunk := &pb.SavesChunk{Data: buf[:n]}
			if first {
				chunk.Version, chunk.User = version, req.GetUser()
				if keys != nil {
					chunk.ArchiveVersion = keys.ArchiveVersion
				}

				first = false
			}

			if sendErr := stream.Send(chunk); sendErr != nil {
				return sendErr
			}
		}

		if err == io.EOF {
			return nil
		}

		if err != nil { //coverage:ignore OS read error on open local save file
			return apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Internal)
		}
	}
}

// checkCaller refuses a caller that names a station registered from another address;
// an unknown station gets NotFound and registers again.
func (h *hubStationAPI) checkCaller(ctx context.Context, stationName string) error {
	switch err := h.stations.CheckStationCaller(ctx, stationName, callerAddress(ctx)); {
	case err == nil:
		return nil
	case errors.Is(err, stations.ErrStationNotFound):
		return apperror.Wrap(err, ErrStationNotRegistered).WithGRPCCode(codes.NotFound)
	default:
		return apperror.Wrap(err, ErrForeignStation).WithGRPCCode(codes.PermissionDenied)
	}
}

// savesAllowed: the station the caller names must be at the caller's address and host the
// player.
func (h *hubStationAPI) savesAllowed(ctx context.Context, user string) bool {
	name := stationName(ctx)
	return h.stations.CheckStationCaller(ctx, name, callerAddress(ctx)) == nil && h.play.SavesAllowed(ctx, name, user)
}

// callerAddress is the IP the call comes from, without the port: a station's calls come from
// one address and many ports.
func callerAddress(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p.Addr == nil {
		return ""
	}

	if tcp, ok := p.Addr.(*net.TCPAddr); ok {
		return tcp.IP.String()
	}

	host, _, err := net.SplitHostPort(p.Addr.String())
	if err != nil {
		return ""
	}

	return host
}

// stationNameKey is the metadata a station names itself with on the saves RPCs; the name is
// honored only from the station's address.
const stationNameKey = "x-station-name"

func stationName(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}

	if v := md.Get(stationNameKey); len(v) > 0 {
		return v[0]
	}

	return ""
}

func savesError(err error) error {
	switch {
	case errors.Is(err, saves.ErrBadUser):
		return apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	case errors.Is(err, saves.ErrTooLarge):
		return apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.ResourceExhausted)
	case errors.Is(err, saves.ErrDeleted):
		return ErrSavesForbidden.WithGRPCCode(codes.PermissionDenied)
	}

	return apperror.Wrap(err, ErrInternal).WithGRPCCode(codes.Internal)
}

// toProtoMode is the system's mode as the station is told it.
func toProtoMode(mode play.Mode) pb.Mode {
	if mode == play.ModeSteam {
		return pb.Mode_MODE_STEAM
	}

	return pb.Mode_MODE_CIRCLE
}
