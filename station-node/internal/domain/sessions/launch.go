package sessions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
)

// The player's data is under the player's key, which only the player's browser has:
// a session starts once the browser, having checked the station, gives it the keys of the data
// on the keys channel of the stream. The station tells the browser where the start is on the same
// channel: when it opens and at each change.

// The states the station tells the player's browser.
const (
	keysWaiting  = "waiting"  // the session waits for the keys
	keysStarting = "starting" // the player's data is being restored and the game started
	keysRunning  = "running"
	keysFailed   = "failed" // the session has ended; reason says why
)

type keysState struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Steam: the session waiting for the keys runs the player's Steam, which the browser asks the
	// player about on a station the owner does not trust.
	Steam bool `json:"steam,omitempty"`
}

// keysMessage is the browser's: the data key and archive version of the player's copy in the
// hub (none for a plain copy or none at all) and those the session's uploads are sealed with; or
// a clean profile, for a station that did not pass the browser's check. Trusted says the owner
// trusts the station with the player's Steam sign-in, which comes along when the browser has one.
type keysMessage struct {
	OldKey     string            `json:"old_key"`
	OldVersion uint64            `json:"old_version"`
	NewKey     string            `json:"new_key"`
	NewVersion uint64            `json:"new_version"`
	Clean      bool              `json:"clean"`
	Trusted    bool              `json:"trusted"`
	SteamLogin map[string]string `json:"steam_sign_in"`
}

var errBadKeys = errors.New("the player's keys message is not valid")

// parseKeys gives the keys of the browser's message, nil keys for a clean profile, and what it
// says of the Steam sign-in: a clean profile is never trusted with it.
func parseKeys(data []byte) (*saves.Keys, SteamSignIn, error) {
	var m keysMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, SteamSignIn{}, errBadKeys
	}

	if m.Clean {
		return nil, SteamSignIn{}, nil
	}

	// A sign-in the station cannot take does not stop the game: Steam asks for the QR.
	in, err := parseSignIn(m.Trusted, m.SteamLogin)
	if err != nil {
		in = SteamSignIn{Trusted: m.Trusted}
	}

	keys, err := parseDataKeys(m)

	return keys, in, err
}

// parseDataKeys checks the data keys of the browser's message.
func parseDataKeys(m keysMessage) (*saves.Keys, error) {
	newKey, err := base64.StdEncoding.DecodeString(m.NewKey)
	if err != nil || len(newKey) != trust.DataKeySize || m.NewVersion <= m.OldVersion {
		return nil, errBadKeys
	}

	keys := &saves.Keys{OldVersion: m.OldVersion, New: newKey, NewVersion: m.NewVersion}

	switch {
	case m.OldVersion == 0 && m.OldKey != "":
		return nil, errBadKeys
	case m.OldVersion > 0:
		if keys.Old, err = base64.StdEncoding.DecodeString(m.OldKey); err != nil || len(keys.Old) != trust.DataKeySize {
			return nil, errBadKeys
		}
	}

	return keys, nil
}

// Launch starts a created session: with keys it restores the player's data they open, with nil
// keys it plays a clean profile of its own; a steam session gets the Steam sign-in
// as the browser said. A start that fails stops the session. The keys are handed over.
func (s *Service) Launch(ctx context.Context, sessionID string, keys *saves.Keys, in SteamSignIn) (*Session, error) {
	const op = "session.Service.Launch"

	log := s.log.With("op", op, fieldSessionID, sessionID)

	s.mu.Lock()
	session, exists := s.sessions[sessionID]
	start := s.waiting[sessionID]

	if !exists || start == nil || session.Status != StatusWaiting {
		s.mu.Unlock()
		keys.Wipe()

		if !exists {
			return nil, ErrSessionNotFound.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
		}

		return nil, ErrSessionStarted.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	session.Status = StatusStarting
	startCtx, cancel := context.WithTimeout(ctx, launchTimeout)
	start.cancel, start.done = cancel, make(chan struct{})
	s.mu.Unlock()

	s.notifyKeys(sessionID)

	userDir, containerID, data, known, err := s.start(startCtx, sessionID, start, keys, in)

	cancel()

	s.mu.Lock()
	session.UserDir, session.Clean, session.ContainerID = userDir, keys == nil, containerID
	stopping := session.Status == StatusStopping

	if err == nil && !stopping {
		session.Status, session.Data, session.StartedAt = StatusReady, data, time.Now()

		s.wg.Add(1)
		//nolint:gosec // G118: the watch outlives the request that started the session
		go s.watch(sessionID, containerID)

		s.followSignIn(sessionID, userDir, known, start.spec, in)
	}

	if err != nil {
		start.failure = failureOf(err)
	}

	result := *session

	close(start.done)
	s.mu.Unlock()

	s.notifyKeys(sessionID)

	if err != nil {
		log.ErrorContext(ctx, "failed to start the session", slog.Any("error", err))

		if stopErr := s.StopSession(context.WithoutCancel(ctx), sessionID); stopErr != nil && !errors.Is(stopErr, ErrSessionStopping) {
			log.ErrorContext(ctx, "failed to stop a session that did not start", slog.Any("error", stopErr))
		}

		s.reportFailedStart(ctx, &result, stopping, err)

		return nil, err
	}

	if stopping {
		return nil, ErrSessionStopping.WithFields(apperror.ErrorFields{fieldSessionID: sessionID})
	}

	log.InfoContext(ctx, "session started", slog.Bool("clean", result.Clean), slog.Bool("data", result.Data))

	return &result, nil
}

// start makes the player's directory — restored with the keys, or a clean one of the session's
// own — and starts the container in it. Whatever it took stays the session's, for StopSession to
// give back: a container that may be left behind is named.
func (s *Service) start(
	ctx context.Context,
	sessionID string,
	start *waiting,
	keys *saves.Keys,
	in SteamSignIn,
) (userDir, containerID string, data bool, known string, err error) {
	userDir = filepath.Join(s.cfg.UsersDir, start.username)
	if keys == nil {
		userDir = filepath.Join(s.cfg.UsersDir, cleanDirPrefix+sessionID)
	}
	// What an earlier game left there may be closed to the station.
	if _, statErr := os.Stat(userDir); statErr == nil {
		s.openToStation(ctx, userDir)
	}

	if makeErr := s.makeUserDir(userDir); makeErr != nil {
		keys.Wipe()
		return "", "", false, "", apperror.Wrap(makeErr, ErrUserDirFailed.WithFields(apperror.ErrorFields{fieldPath: userDir}))
	}

	// The player may have played on another station since: their data comes from the hub
	// first. Without the hub the game starts with what this station still has; with nothing
	// here it does not start, for its final upload would replace the player's copy in the hub
	// with a new game's. A copy the hub sent that is not the one the browser's key
	// opens never falls back: that would hide a substituted or rolled back copy.
	data = keys != nil && s.saves != nil
	if !data {
		keys.Wipe()
	} else if restoreErr := s.restore(ctx, start.username, *keys); restoreErr != nil {
		return userDir, "", false, "", restoreErr
	}

	spec, known, err := readySignIn(start.spec, userDir, in)
	if err != nil {
		return userDir, "", false, "", err
	}

	if mountErr := s.makeShaderCacheMountpoint(userDir); mountErr != nil {
		return userDir, "", false, "", apperror.Wrap(mountErr, ErrUserDirFailed.WithFields(apperror.ErrorFields{fieldPath: userDir}))
	}

	// The restored copy is the station's; the game, as its own user, must be able to write it.
	if shareErr := s.shareWithGame(userDir); shareErr != nil {
		return userDir, "", false, "", apperror.Wrap(shareErr, ErrUserDirFailed.WithFields(apperror.ErrorFields{fieldPath: userDir}))
	}
	// And to own it: the session sets modes and times on the prefix it finds.
	if giveErr := s.giveToGame(ctx, userDir); giveErr != nil {
		return userDir, "", false, "", apperror.Wrap(giveErr, ErrUserDirFailed.WithFields(apperror.ErrorFields{fieldPath: userDir}))
	}

	spec.Mounts = slices.Clone(spec.Mounts)
	spec.Mounts[0].Source = userDir

	containerID, err = s.runner.Run(ctx, spec)
	if err != nil {
		// A failed or canceled run can leave the container behind: it must not keep the
		// devices and sockets about to be handed to another session.
		return userDir, spec.Name, false, "", apperror.Wrap(err,
			ErrContainerStart.WithFields(apperror.ErrorFields{"image": s.cfg.Image}))
	}

	return userDir, containerID, data, known, nil
}

// restore brings the player's data from the hub, falling back to the station's own copy only while
// the hub cannot be reached.
func (s *Service) restore(ctx context.Context, user string, keys saves.Keys) error {
	err := s.saves.Restore(ctx, user, keys)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, saves.ErrOtherCopy), errors.Is(err, trust.ErrArchiveDamaged):
		return err
	case !s.saves.HasCopy(user):
		return apperror.Wrap(err, ErrSavesUnavailable)
	}

	s.log.WarnContext(ctx, "failed to restore the player's data from the hub, playing with the local copy",
		slog.String("user", user), slog.Any("error", err))

	return nil
}

// failureOf tells the player why the start failed.
func failureOf(err error) string {
	switch {
	case errors.Is(err, saves.ErrOtherCopy), errors.Is(err, trust.ErrArchiveDamaged):
		return "your saved games did not open on the server"
	case errors.Is(err, ErrSavesUnavailable):
		return "the server could not get your saved games"
	default:
		return "the game could not start on the server"
	}
}

// keysOpen keeps the keys channel of the session's current stream and tells the browser where
// the start is.
func (s *Service) keysOpen(sessionID string, generation uint64, send func([]byte) error) {
	s.mu.Lock()

	current := s.generations[sessionID] == generation
	if current {
		s.senders[sessionID] = send
	}
	s.mu.Unlock()

	if current {
		s.notifyKeys(sessionID)
	}
}

// keysCame starts the session with the keys the browser gave, unless it has started already.
func (s *Service) keysCame(sessionID string, generation uint64, data []byte) {
	log := s.log.With("op", "session.Service.keysCame", fieldSessionID, sessionID)

	keys, in, err := parseKeys(data)
	if err != nil {
		log.Warn("the player's browser sent keys the station cannot use", slog.Any("error", err))
		return
	}

	s.mu.Lock()
	session := s.sessions[sessionID]
	waits := !s.stopped && s.generations[sessionID] == generation && session != nil && session.Status == StatusWaiting
	// The player is here and the start begins: no wait for the player while it runs. A stopping
	// service starts nothing, and Stop waits for what started before.
	if waits {
		s.disarmWaitLocked(sessionID)
		s.wg.Add(1)
	}
	s.mu.Unlock()

	if !waits {
		keys.Wipe()
		s.notifyKeys(sessionID)

		return
	}

	go func() {
		defer s.wg.Done()

		if _, launchErr := s.Launch(s.ctx, sessionID, keys, in); launchErr != nil && errors.Is(launchErr, ErrSessionStarted) { //coverage:ignore two keys messages at once, both seeing the session wait
			s.notifyKeys(sessionID)
		}
	}()
}

// notifyKeys tells the browser on the keys channel of the session's current stream where the
// start is; the messages go in the order of the states.
func (s *Service) notifyKeys(sessionID string) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()

	s.mu.Lock()
	send := s.senders[sessionID]
	state := s.keysStateLocked(sessionID)
	s.mu.Unlock()

	if send == nil {
		return
	}

	msg, err := json.Marshal(state)
	if err == nil {
		err = send(msg)
	}

	if err != nil {
		s.log.Warn("failed to tell the player's browser where the start is",
			slog.String(fieldSessionID, sessionID), slog.Any("error", err))
	}
}

// keysStateLocked is where the start of the session is; s.mu is held.
func (s *Service) keysStateLocked(sessionID string) keysState {
	session := s.sessions[sessionID]
	if session == nil {
		return keysState{State: keysFailed, Reason: "the session has ended"}
	}
	// A failed start is told before the session it stops is gone.
	if start := s.waiting[sessionID]; start != nil && start.failure != "" {
		return keysState{State: keysFailed, Reason: start.failure}
	}

	switch session.Status {
	case StatusWaiting:
		start := s.waiting[sessionID]
		return keysState{State: keysWaiting, Steam: start != nil && steamSession(start.spec)}
	case StatusStarting:
		return keysState{State: keysStarting}
	case StatusReady:
		return keysState{State: keysRunning}
	case StatusStopping:
	}

	return keysState{State: keysFailed, Reason: "the session has ended"}
}
