package sessions

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	lib "github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
)

// CreateSession takes a slot and the resources of a session for the player; the player's keys
// start it later (Launch). On any failure everything taken so far is given back.
func (s *Service) CreateSession(ctx context.Context, params CreateParams) (*Session, error) {
	const op = "session.Service.CreateSession"

	log := s.log.With("op", op)

	if !sessionIDPattern.MatchString(params.SessionID) || !usernamePattern.MatchString(params.Username) {
		return nil, ErrInvalidParams.WithFields(apperror.ErrorFields{
			fieldSessionID: params.SessionID,
			"username":     params.Username,
		})
	}

	if err := s.reserveSlot(params); err != nil {
		return nil, err
	}

	if s.saves != nil {
		s.saves.Hold(params.Username)
	}

	session, devices, start, err := s.prepareSession(ctx, params)

	s.mu.Lock()
	delete(s.creating, params.Username)

	stopped := s.stopped
	if err == nil && !stopped {
		s.sessions[session.ID] = session
		s.devices[session.ID] = devices
		s.waiting[session.ID] = start
	}
	s.mu.Unlock()

	if err != nil {
		if s.saves != nil {
			s.saves.Let(params.Username)
		}

		return nil, err
	}

	if stopped {
		if s.saves != nil {
			s.saves.Let(params.Username)
		}
		// The service was stopped meanwhile; nobody else owns what the session took.
		devices.close()
		s.removeSteamSession(context.WithoutCancel(ctx), session.ID)
		_ = s.resources.Give(context.WithoutCancel(ctx), session.Username)

		return nil, ErrServiceStopped
	}

	s.armWait(session.ID, s.cfg.StartTimeout)

	log.InfoContext(ctx, "session created, waiting for the player's keys",
		slog.String(fieldSessionID, session.ID),
		slog.String("username", session.Username),
		slog.String("game", session.GameName),
		slog.Int("video_port", session.VideoPort),
		slog.Int("audio_port", session.AudioPort),
	)

	result := *session

	return &result, nil
}

func (s *Service) reserveSlot(params CreateParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stopped || s.ctx == nil {
		return ErrServiceStopped
	}

	if _, exists := s.sessions[params.SessionID]; exists {
		return ErrSessionExists.WithFields(apperror.ErrorFields{fieldSessionID: params.SessionID})
	}
	// Resources are allocated per user, so a user can hold one session at a time.
	if _, busy := s.creating[params.Username]; busy {
		return ErrUserHasSession.WithFields(apperror.ErrorFields{"username": params.Username})
	}

	for _, session := range s.sessions {
		if session.Username == params.Username {
			return ErrUserHasSession.WithFields(apperror.ErrorFields{"username": params.Username})
		}
	}

	if len(s.sessions)+len(s.creating) >= s.cfg.MaxSessions {
		return ErrNoFreeSlots
	}

	s.creating[params.Username] = struct{}{}

	return nil
}

// prepareSession takes what the session streams with: the game, its resources and their
// sockets. The player's data and the container wait for the player's keys.
func (s *Service) prepareSession(
	ctx context.Context,
	params CreateParams,
) (*Session, sessionDevices, *waiting, error) {
	game, err := s.games.GetGameByID(ctx, params.GameID)
	if err != nil {
		return nil, sessionDevices{}, nil, apperror.Wrap(err,
			ErrGameNotFound.WithFields(apperror.ErrorFields{"game_id": params.GameID}))
	}

	held, err := s.resources.Take(ctx, params.Username, params.InputVendor, params.InputProduct)
	if err != nil {
		return nil, sessionDevices{}, nil, apperror.Wrap(err, ErrAllocationFailed)
	}

	gameName := game.Name
	if params.GameName != "" {
		gameName = params.GameName
	}

	session, devices, start, err := s.prepare(ctx, params, gameName, game, held)
	if err != nil {
		cleanupCtx := context.WithoutCancel(ctx)
		s.removeSteamSession(cleanupCtx, params.SessionID)

		if releaseErr := s.resources.Give(cleanupCtx, params.Username); releaseErr != nil {
			s.log.ErrorContext(ctx, "failed to release resources of a failed session",
				slog.String(fieldSessionID, params.SessionID), slog.Any("error", releaseErr))
		}

		return nil, sessionDevices{}, nil, err
	}

	return session, devices, start, nil
}

// prepare builds the container of the session but for the player's directory and opens the
// sockets the stream reads; in the steam mode it also readies the session's Steam.
//
//nolint:gocyclo,funlen // refactor: split when the station is refactored
func (s *Service) prepare(
	ctx context.Context,
	params CreateParams,
	gameName string,
	game lib.Game,
	held Held,
) (*Session, sessionDevices, *waiting, error) {
	gamePath := game.Path
	width, height := s.cfg.Video.sizeFor(params.DisplayWidth, params.DisplayHeight)
	input, listeners := held.Pad, held.Media

	if input == nil || listeners == nil || listeners.VideoPort() == 0 || listeners.AudioPort() == 0 {
		return nil, sessionDevices{}, nil, ErrResourcesNotUsable
	}

	uid, gid := s.gameUser()

	var devices []string

	for _, dev := range []string{s.cfg.RenderNode, s.cfg.CardNode, input.EvdevPath()} {
		if dev != "" {
			devices = append(devices, dev)
		}
	}

	spec := ContainerSpec{
		Name:        s.cfg.ContainerPrefix + containerNamePrefix + params.SessionID,
		Image:       s.cfg.Image,
		NetworkMode: s.cfg.NetworkMode,
		User:        strconv.Itoa(uid) + ":" + strconv.Itoa(gid),
		Groups:      deviceGroups(devices),
		Locked:      true,
		PidsLimit:   s.cfg.PidsLimit,
		Memory:      s.cfg.Memory,
		Devices:     devices,
		Mounts: []Mount{
			{Target: containerHome},
			{Source: filepath.Dir(gamePath), Target: containerGameDir, ReadOnly: true},
		},
		Env: map[string]string{
			"GAME_ID":        gameSlug(gameName),
			"GAME_EXEC":      filepath.Base(gamePath),
			"WIDTH":          strconv.Itoa(width),
			"HEIGHT":         strconv.Itoa(height),
			"FPS":            strconv.Itoa(s.cfg.Video.FPS),
			"VIDEO_BITRATE":  strconv.Itoa(s.cfg.Video.Bitrate),
			"VIDEO_GOP":      strconv.Itoa(s.cfg.Video.GOP),
			"VIDEO_PKT_SIZE": strconv.Itoa(s.cfg.Video.PacketSize),
			"VIDEO_PROFILE":  s.cfg.Video.Profile,
			"AUDIO_BITRATE":  strconv.Itoa(s.cfg.Audio.Bitrate),
			"AUDIO_FRAME_MS": strconv.Itoa(s.cfg.Audio.FrameMs),
			"RTP_HOST":       s.cfg.RTPHost,
			"VIDEO_PORT":     strconv.Itoa(listeners.VideoPort()),
			"AUDIO_PORT":     strconv.Itoa(listeners.AudioPort()),
		},
	}

	if s.cfg.MediaDriver != "" {
		spec.Env["MEDIA_DRIVER"] = s.cfg.MediaDriver
	}

	// The steam mode runs the game through the player's Steam, which the session image carries: the
	// session's library of the game at the station's library's path, writable over the station's
	// (Steam takes a library it cannot write to for gone), and a network that reaches the internet.
	useSockets := s.cfg.NetworkMode == NetworkNone

	if s.modes.Get() == mode.Steam {
		if game.SteamAppID == 0 || game.Library == "" {
			return nil, sessionDevices{}, nil, ErrGameNotFound.WithFields(apperror.ErrorFields{"game_id": params.GameID, "cause": "not a Steam game"})
		}

		spec.NetworkMode = s.cfg.Steam.Network
		spec.DNS = s.cfg.Steam.DNS
		// Steam writes its own directory in the image: no read-only root, but no privileges.
		spec.Locked, spec.Unprivileged = false, true
		// The game's folder of the circle mode gives way to the session's library.
		spec.Mounts = spec.Mounts[:1]
		spec.SecurityOpts = s.cfg.Steam.securityOpts()
		spec.ShmSize = steamShmSize
		delete(spec.Env, "GAME_EXEC")
		spec.Env["GAME_LAUNCHER"] = "steam"
		spec.Env["STEAM_APP_ID"] = strconv.FormatUint(uint64(game.SteamAppID), 10)
		spec.Env["STEAM_LIBRARY"] = game.Library
		useSockets = true

		steamMounts, err := s.prepareSteamSession(ctx, params.SessionID, game.Library, game.SteamAppID)
		if err != nil {
			return nil, sessionDevices{}, nil, apperror.Wrap(err,
				ErrContainerStart.WithFields(apperror.ErrorFields{"image": s.cfg.Image, "cause": "steam"}))
		}

		spec.Mounts = append(spec.Mounts, steamMounts...)
	}

	if s.cfg.ShaderCacheDir != "" {
		var steamAppID uint32
		if s.modes.Get() == mode.Steam {
			steamAppID = game.SteamAppID
		}

		if err := s.stationShaderCache(&spec, steamAppID); err != nil {
			return nil, sessionDevices{}, nil, apperror.Wrap(err, ErrResourcesNotUsable)
		}
	}

	var (
		text   *helperChannel
		mic    *helperChannel
		video  *videoControl
		cursor *cursorRelay
	)

	if useSockets { //nolint:nestif // refactor: split when the station is refactored
		dir, err := s.socketDir(params.SessionID)
		if err != nil {
			return nil, sessionDevices{}, nil, apperror.Wrap(err, ErrResourcesNotUsable)
		}

		if listenErr := listeners.ListenOnUnixSockets(dir); listenErr != nil {
			_ = os.RemoveAll(dir)
			return nil, sessionDevices{}, nil, apperror.Wrap(listenErr, ErrResourcesNotUsable)
		}

		spec.Mounts = append(spec.Mounts, Mount{Source: dir, Target: containerSocketDir})
		spec.Env["RTP_SOCKET_DIR"] = containerSocketDir

		cursor = &cursorRelay{}
		// The sockets below have shorter names than the RTP ones bound above, so the length of a
		// path does not fail them: a directory the station just made.
		if text, err = listenText(dir, cursor); err != nil { //coverage:ignore see above
			return nil, sessionDevices{}, nil, apperror.Wrap(err, ErrResourcesNotUsable)
		}

		if video, err = listenVideoControl(dir, s.cfg.Video.MinBitrate, s.cfg.Video.Bitrate, s.cfg.Video.FPS, s.uplink); err != nil {
			text.close()
			return nil, sessionDevices{}, nil, apperror.Wrap(err, ErrResourcesNotUsable)
		}

		video.log = s.log

		if mic, err = listenHelper(dir, MicSocketName, nil); err != nil { //coverage:ignore see above
			text.close()
			video.close()

			return nil, sessionDevices{}, nil, apperror.Wrap(err, ErrResourcesNotUsable)
		}
	} else if limit := 2 * s.cfg.Video.FPS; s.cfg.Video.GOP > limit {
		// Nobody can ask this encoder for a key frame: a player who connects waits for the
		// next one.
		spec.Env["VIDEO_GOP"] = strconv.Itoa(limit)
	}

	var stopSteam func()
	if s.modes.Get() == mode.Steam {
		stopSteam = s.attachSteamInput(ctx, params.SessionID, input.EvdevPath(), &spec)
	}

	return &Session{
		ID:          params.SessionID,
		Username:    params.Username,
		GameID:      params.GameID,
		GameName:    gameName,
		Status:      StatusWaiting,
		VideoPort:   listeners.VideoPort(),
		AudioPort:   listeners.AudioPort(),
		InputDevice: input.EvdevPath(),
		CreatedAt:   time.Now(),
	}, sessionDevices{listeners: listeners, input: input, text: text, video: video, mic: mic, cursor: cursor, steamInput: stopSteam}, &waiting{username: params.Username, spec: spec}, nil
}

// gameUser is the uid and gid the game runs as: the configured game user or the station's.
func (s *Service) gameUser() (int, int) {
	if s.separateGameUser() {
		return s.cfg.GameUID, s.cfg.GameGID
	}

	return os.Getuid(), os.Getgid()
}

func (s *Service) separateGameUser() bool {
	return s.cfg.GameUID != 0 && s.cfg.GameUID != os.Getuid()
}

// gameSlug names the game to the session (GAME_ID, in its log); the player's prefix is one
// for all games. It is built from the game name because the scanner gives a game a
// new id on every rescan.
func gameSlug(name string) string {
	slug := strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if slug == "" {
		return "game"
	}

	return slug
}
