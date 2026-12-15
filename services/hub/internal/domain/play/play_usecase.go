package play

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strconv"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

const createPlaySessionTimeout = 2 * time.Minute

var errStationSteamNotReady = apperror.New("command-execution", "STEAM_NOT_READY", "")

// BindPlayer starts a play session of the game for the player on the best station that
// takes it, and returns its id; a player who is already playing the game gets their session.
func (s *Service) BindPlayer(ctx context.Context, input BindPlayerInputDTO) (string, error) {
	log := s.log.With(slog.String("op", "play.BindPlayer"))

	player, err := s.authorize(ctx, input.Credentials)
	if err != nil {
		return "", err
	}

	if limitErr := s.allowPlay(ctx, player); limitErr != nil {
		return "", limitErr
	}

	unlock, lockErr := s.lockPlayer(ctx, player.UserID)
	if lockErr != nil {
		return "", lockErr
	}
	defer unlock()

	if s.SavesForgotten(ctx, player.DirectoryName()) {
		return "", ErrPlayerForgotten
	}

	if current, ok, findErr := s.sessions.FindByOwner(ctx, player.UserID); findErr == nil && ok {
		if current.GameID == input.GameID {
			log.InfoContext(ctx, "player goes back to their session", slog.String("session_id", current.SessionID))
			return current.SessionID, nil
		}

		return "", ErrPlayerHasSession
	}

	game, err := s.playableGame(ctx, log, player, input.GameID)
	if err != nil {
		return "", err
	}

	candidates, err := s.candidateStations(ctx, log, input)
	if err != nil {
		return "", err
	}

	sessionID := s.identy.GenerateID()
	ctx = context.WithoutCancel(ctx)

	var refusals []error

	for _, station := range candidates {
		ok, refusal := s.bindToStation(ctx, log, player, input, game, station, sessionID)
		if ok {
			return sessionID, nil
		}

		if refusal != nil {
			refusals = append(refusals, refusal)
		}
	}

	return "", bindFailure(refusals)
}

func (s *Service) bindToStation(
	ctx context.Context,
	log *slog.Logger,
	player Player,
	input BindPlayerInputDTO,
	game library.Game,
	station, sessionID string,
) (bool, error) {
	gameSourceID, ok := s.library.SourceID(ctx, station, input.GameID)
	if !ok {
		log.WarnContext(ctx, "the station no longer has the game", slog.String("station", station))
		return false, nil
	}

	before := s.grantSaves(ctx, player.DirectoryName(), station, createPlaySessionTimeout+time.Minute)
	cmd := stations.NewCommandBuilder[stations.CreatePlaySessionPayload](stations.CommandTypeCreatePlaySession).
		WithRetries(0).WithTimeout(createPlaySessionTimeout).
		Build(stations.CreatePlaySessionPayload{
			GameID:        gameSourceID,
			GameName:      game.Name,
			Username:      player.DirectoryName(),
			SessionID:     sessionID,
			Platform:      input.Platform,
			InputType:     input.InputType,
			InputVendor:   input.InputVendor,
			InputProduct:  input.InputProduct,
			DisplayWidth:  input.DisplayWidth,
			DisplayHeight: input.DisplayHeight,
		})

	response, err := s.commands.SendCommand(ctx, station, &cmd)
	if err != nil {
		log.ErrorContext(ctx, "failed to send command", slog.Any("error", err))

		s.undoGrant(ctx, player.DirectoryName(), station, before)

		return false, err
	}

	if response.Status == stations.CommandStatusCompleted {
		hostID := s.lookupStationOwner(ctx, log, station)
		if err := s.sessions.CreateSession(ctx, sessionID, station, player.UserID, input.GameID, input.Credentials.SessionID, hostID); err != nil {
			log.ErrorContext(ctx, "failed to create signaling session", slog.Any("error", err))

			s.undoGrant(ctx, player.DirectoryName(), station, before)

			return false, nil
		}

		log.InfoContext(ctx, "player bound to station", slog.String("station_id", station), slog.String("session_id", sessionID))

		return true, nil
	}

	log.ErrorContext(ctx, "failed to bind player to station", slog.String("station_id", station), slog.String("session_id", sessionID), slog.String("error", response.ErrorMessage))

	s.undoGrant(ctx, player.DirectoryName(), station, before)

	return false, nil
}

func (s *Service) playableGame(ctx context.Context, log *slog.Logger, player Player, gameID string) (library.Game, error) {
	game, err := s.library.Game(ctx, gameID)
	if err != nil {
		log.ErrorContext(ctx, "game not found", slog.String("game_id", gameID), slog.Any("error", err))

		if errors.Is(err, ErrUnknownGame) {
			return library.Game{}, apperror.Wrap(err, ErrGameNotFound)
		}

		return library.Game{}, apperror.Wrap(err, ErrFailedToGetGame)
	}

	if ownershipErr := s.checkSteamOwnership(ctx, player, game.SteamAppID); ownershipErr != nil {
		return library.Game{}, ownershipErr
	}

	return game, nil
}

func (s *Service) allowPlay(ctx context.Context, player Player) error {
	if s.plays == nil {
		return nil
	}

	wait, err := s.plays.Allow(ctx, strconv.FormatInt(player.UserID, 10))
	if err != nil {
		return err
	}

	if wait > 0 {
		return ErrTooManyPlays.WithFields(apperror.ErrorFields{"retry_after": strconv.Itoa(int(math.Ceil(wait.Seconds())))})
	}

	return nil
}

func (s *Service) candidateStations(ctx context.Context, log *slog.Logger, input BindPlayerInputDTO) ([]string, error) {
	found, err := s.metadata.FindOptimalStations(ctx, input.Lon, input.Lat, s.library.GameStations(ctx, input.GameID))
	if err != nil {
		log.ErrorContext(ctx, "failed to find optimal stations", slog.Any("error", err))
		return nil, apperror.Wrap(err, ErrFailedToGetOptimalStations)
	}

	if len(found) == 0 { //coverage:ignore FindOptimalStations returns ErrNoStationsAvailable when empty
		log.ErrorContext(ctx, "no stations found", slog.String("game_id", input.GameID))
		return nil, ErrNoOptimalStationsFound
	}

	return found, nil
}

func (s *Service) lookupStationOwner(ctx context.Context, log *slog.Logger, stationName string) int64 {
	if s.stationOwners == nil || s.lifecycle == nil {
		return 0
	}

	owner, err := s.stationOwners(ctx, s.lifecycle.StationAddress(ctx, stationName))
	if err != nil {
		log.WarnContext(ctx, "station owner not found", slog.Any("error", err))
		return 0
	}

	return owner
}

func bindFailure(refusals []error) error {
	for _, err := range refusals {
		if errors.Is(err, errStationSteamNotReady) {
			return ErrStationSteamNotReady
		}
	}

	return ErrFailedToBindPlayerToStation
}

// ConnectPlayer attaches the player's signaling connection to its session and asks the
// station for a new WebRTC connection.
func (s *Service) ConnectPlayer(ctx context.Context, sessionID string, creds Credentials) (*WebRTCSignalingStream, error) {
	log := s.log.With(slog.String("op", "play.ConnectPlayer"), slog.String("session_id", sessionID))

	player, err := s.authorize(ctx, creds)
	if err != nil {
		return nil, err
	}

	owned, err := s.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if owned.OwnerID != player.UserID {
		return nil, ErrPlaySessionNotFound
	}

	_ = s.sessions.SetLoginSession(ctx, sessionID, creds.SessionID)

	unlock, lockErr := s.lockSession(ctx, sessionID)
	if lockErr != nil {
		return nil, lockErr
	}
	defer unlock()

	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	stream, err := s.sessions.AttachClient(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	cmdCtx := context.WithoutCancel(ctx)
	cmd := stations.NewCommandBuilder[stations.SessionCommandPayload](stations.CommandTypeStartPlaySession).
		WithRetries(0).
		Build(stations.SessionCommandPayload{SessionID: sessionID})

	response, err := s.commands.SendCommand(cmdCtx, stream.StationName, &cmd)
	if errors.Is(err, stations.ErrCommandTimeout) {
		log.ErrorContext(ctx, "station did not answer the start of the stream, the session stays paused", slog.Any("error", err))

		if detachErr := s.sessions.DetachClient(cmdCtx, sessionID); detachErr != nil {
			log.ErrorContext(ctx, "failed to detach the player", slog.Any("error", detachErr))
		}

		return nil, err
	}

	if err == nil && response.Status != stations.CommandStatusCompleted {
		err = ErrFailedToStartPlaySession.WithFields(apperror.ErrorFields{"error": response.ErrorMessage})
	}

	if err != nil {
		log.ErrorContext(ctx, "station did not start the play session, stopping it", slog.Any("error", err))
		s.stopPlaySession(cmdCtx, stream.StationName, sessionID)

		return nil, err
	}

	log.InfoContext(ctx, "player connected, stream starting", slog.String("station_id", stream.StationName))

	return stream, nil
}

// DisconnectPlayer detaches the player's signaling connection and pauses the session on
// the station.
func (s *Service) DisconnectPlayer(ctx context.Context, sessionID string) {
	log := s.log.With(slog.String("op", "play.DisconnectPlayer"), slog.String("session_id", sessionID))

	unlock, lockErr := s.lockSession(ctx, sessionID)
	if lockErr != nil {
		return
	}
	defer unlock()

	sess, err := s.sessions.GetSession(ctx, sessionID)
	if err != nil {
		log.DebugContext(ctx, "signaling session is already gone", slog.Any("error", err))
		return
	}

	if detachErr := s.sessions.DetachClient(ctx, sessionID); detachErr != nil {
		log.DebugContext(ctx, "signaling session is already gone", slog.Any("error", detachErr))
		return
	}

	s.grantSaves(ctx, Player{UserID: sess.OwnerID}.DirectoryName(), sess.StationName, savesGrantAfterSession)

	cmd := stations.NewCommandBuilder[stations.SessionCommandPayload](stations.CommandTypePausePlaySession).
		WithRetries(0).
		Build(stations.SessionCommandPayload{SessionID: sessionID})

	response, err := s.commands.SendCommand(ctx, sess.StationName, &cmd)
	if err == nil && response.Status != stations.CommandStatusCompleted {
		err = errors.New(response.ErrorMessage)
	}

	if err != nil {
		log.WarnContext(ctx, "station did not pause the play session", slog.Any("error", err))
		return
	}

	log.InfoContext(ctx, "player disconnected, session paused")
}

// CurrentPlay tells the player whether they have a play session and of which game.
func (s *Service) CurrentPlay(ctx context.Context, creds Credentials) (CurrentPlayDTO, bool, error) {
	player, err := s.authorize(ctx, creds)
	if err != nil {
		return CurrentPlayDTO{}, false, err
	}

	sess, ok, err := s.sessions.FindByOwner(ctx, player.UserID)
	if err != nil || !ok {
		return CurrentPlayDTO{}, false, err
	}

	return CurrentPlayDTO{GameID: sess.GameID, Connected: sess.Attached, LoginSession: sess.LoginSession}, true, nil
}

// EndPlay ends the player's own session of gameID.
func (s *Service) EndPlay(ctx context.Context, creds Credentials, gameID string) error {
	player, err := s.authorize(ctx, creds)
	if err != nil {
		return err
	}

	unlock, lockErr := s.lockPlayer(ctx, player.UserID)
	if lockErr != nil {
		return lockErr
	}
	defer unlock()

	sess, ok, err := s.sessions.FindByOwner(ctx, player.UserID)
	if err != nil || !ok {
		return err
	}

	if sess.GameID != gameID {
		return ErrPlaySessionNotFound
	}

	// The stop outlives the player's request: the station stops the game whether or not the
	// browser waits: a request whose connection dropped two seconds in had the hub give up on the
	// station's answer.
	s.stopPlaySession(context.WithoutCancel(ctx), sess.StationName, sess.SessionID)

	return nil
}

// RouteSignalingMessageToClient routes a signaling message from station to client.
func (s *Service) RouteSignalingMessageToClient(ctx context.Context, message *stations.WebRTCSignalingMessage) error {
	log := s.log.With(
		slog.String("op", "play.RouteSignalingMessageToClient"),
		slog.String("session_id", message.SessionID),
		slog.String("message_type", string(message.MessageType)),
	)

	sess, err := s.sessions.GetSession(ctx, message.SessionID)
	if err != nil {
		log.ErrorContext(ctx, "failed to route message to client", slog.Any("error", err))
		return err
	}

	if sess.StationName != message.StationName {
		log.WarnContext(ctx, "station wrote to another station's session", slog.String("station", message.StationName))
		return ErrForeignSession
	}

	if message.MessageType == stations.WebRTCSignalingMessageTypeOffer {
		s.attachStationCert(ctx, log, sess.StationName, message)
	}

	if err := s.sessions.RouteToClient(ctx, message); err != nil {
		log.ErrorContext(ctx, "failed to route message to client", slog.Any("error", err))
		return err
	}

	return nil
}

func (s *Service) attachStationCert(ctx context.Context, log *slog.Logger, stationName string, message *stations.WebRTCSignalingMessage) {
	message.StationCert = nil

	if s.stationCerts == nil || s.lifecycle == nil {
		return
	}

	address := s.lifecycle.StationAddress(ctx, stationName)

	cert, err := s.stationCerts(ctx, address)
	if err != nil {
		log.WarnContext(ctx, "station certificate not found", slog.String("address", address), slog.Any("error", err))
		return
	}

	if cert == nil {
		log.WarnContext(ctx, "station has no certificate", slog.String("station", stationName))
	}

	message.StationCert = cert
}

// RouteSignalingMessageToStation routes a signaling message from client to station.
func (s *Service) RouteSignalingMessageToStation(ctx context.Context, message *stations.WebRTCSignalingMessage) error {
	if err := s.sessions.RouteToStation(ctx, message); err != nil {
		s.log.ErrorContext(ctx, "failed to route message to station",
			slog.String("session_id", message.SessionID), slog.Any("error", err))

		return err
	}

	return nil
}

// EndSessionFromStation closes a session when the station reports it ended.
func (s *Service) EndSessionFromStation(ctx context.Context, stationID, sessionID string) {
	log := s.log.With(slog.String("op", "play.EndSessionFromStation"),
		slog.String("station_id", stationID), slog.String("session_id", sessionID))

	sess, err := s.sessions.GetSession(ctx, sessionID)
	if err != nil {
		return
	}

	if sess.StationName != stationID {
		log.WarnContext(ctx, "a station reported the end of a session it does not run")
		return
	}

	s.grantSaves(ctx, Player{UserID: sess.OwnerID}.DirectoryName(), stationID, savesGrantAfterSession)

	if err := s.sessions.CloseSession(ctx, sessionID); err == nil {
		log.InfoContext(ctx, "play session ended on the station")
	}
}

// WatchLogins checks every interval that open play sessions still have valid logins and
// sweeps expired idle sessions.
func (s *Service) WatchLogins(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.CheckLogins(ctx)
			_ = s.sessions.SweepExpired(ctx)
		}
	}
}

// CheckLogins stops play sessions whose player's login was revoked or who was blocked.
func (s *Service) CheckLogins(ctx context.Context) {
	log := s.log.With(slog.String("op", "play.CheckLogins"))

	sessions, err := s.sessions.ListSessions(ctx)
	if err != nil {
		log.WarnContext(ctx, "failed to list sessions for login check", slog.Any("error", err))
		return
	}

	for _, sess := range sessions {
		if sess.LoginSession == "" {
			continue
		}

		alive, err := s.players.LoginAlive(ctx, sess.OwnerID, sess.LoginSession)
		if err != nil {
			log.WarnContext(ctx, "failed to check a player's login", slog.String("session_id", sess.SessionID), slog.Any("error", err))
			continue
		}

		if !alive {
			log.InfoContext(ctx, "the player's login is revoked or the player is blocked, stopping the session",
				slog.String("session_id", sess.SessionID))
			s.stopPlaySession(ctx, sess.StationName, sess.SessionID)
		}
	}
}

func (s *Service) stopPlaySession(ctx context.Context, stationName, sessionID string) {
	cmd := stations.NewCommandBuilder[stations.SessionCommandPayload](stations.CommandTypeStopPlaySession).
		WithRetries(0).
		Build(stations.SessionCommandPayload{SessionID: sessionID})

	response, err := s.commands.SendCommand(ctx, stationName, &cmd)
	if err == nil && response.Status != stations.CommandStatusCompleted {
		err = errors.New(response.ErrorMessage)
	}

	if err != nil {
		s.log.WarnContext(ctx, "the station did not stop the session, it ends when nobody comes back",
			slog.String("session_id", sessionID), slog.Any("error", err))
	}

	s.EndSessionFromStation(ctx, stationName, sessionID)
}
