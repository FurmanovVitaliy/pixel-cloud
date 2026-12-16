package sessions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
)

// The steam mode's Steam lives on the station, not in the session image: a client the
// station keeps up to date as its own user, and a copy of it for each session, with copies of the
// Steam Linux Runtimes of the game's library. A session writes only its copies, which go with it,
// so nothing one player's game changes reaches the next player's Steam.
const (
	// steamClientDir holds the client's versions, one directory each, and steamCurrent, the link
	// to the one sessions copy.
	steamClientDir = "client"
	steamCurrent   = "current"
	// steamSessionsDir holds the copies of the running sessions.
	steamSessionsDir = "sessions"
	// steamUpdatedMark and steamCopiedMark are written last by steam-update.sh and steam-copy.sh.
	steamUpdatedMark = ".pixelcloud-updated"
	steamCopiedMark  = ".copied"

	steamUpdatePrefix  = "steam-update-"
	steamUpdateTimeout = 30 * time.Minute
	// steamUpdateEvery is how often the station brings its client up to date; a session's Steam
	// updates its own copy meanwhile.
	steamUpdateEvery = 24 * time.Hour
	steamCopyTimeout = 5 * time.Minute

	containerSteamDir = "/opt/steam"
)

// ErrSteamNotReady means the station has no Steam client yet; it is being downloaded.
var ErrSteamNotReady = errors.New("the station's Steam client is not downloaded yet")

func (s *Service) isSteamMode() bool {
	return s.modes.Get() == mode.Steam
}

// steamClient is the client version sessions copy, or "" when there is none yet.
func (s *Service) steamClient() string {
	dir := filepath.Join(s.cfg.SteamDir, steamClientDir)

	target, err := os.Readlink(filepath.Join(dir, steamCurrent))
	if err != nil || strings.Contains(target, "/") {
		return ""
	}

	return filepath.Join(dir, target)
}

// keepSteamUpdated brings the station's client up to date now, if the mode is steam, and then
// every steamUpdateEvery until ctx ends.
func (s *Service) keepSteamUpdated(ctx context.Context) {
	ticker := time.NewTicker(steamUpdateEvery)
	defer ticker.Stop()

	for {
		s.updateSteamClient(ctx)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C: //coverage:ignore steamUpdateEvery is hours, no test waits for it
		case <-s.steamWanted:
		}
	}
}

// wantSteam asks keepSteamUpdated for an update now.
func (s *Service) wantSteam() {
	select {
	case s.steamWanted <- struct{}{}:
	default:
	}
}

// updateSteamClient makes a new version of the client from the current one, or from the
// image's bootstrapper, has Steam update it in a container as the station's own user, and makes
// it current. The game's user never writes a version: a session copies it.
func (s *Service) updateSteamClient(ctx context.Context) {
	if s.cfg.SteamDir == "" || !s.isSteamMode() {
		return
	}

	log := s.log

	if err := s.runSteamUpdate(ctx); err != nil {
		log.ErrorContext(ctx, "failed to update the station's Steam client", slog.Any("error", err))
		return
	}

	log.InfoContext(ctx, "the station's Steam client is up to date", slog.String("client", s.steamClient()))

	// The spare is of the client before: the next session's copies are made again ahead.
	if library := s.spareLibrary(); library != "" {
		s.makeSpareLater(library)
	}
}

func (s *Service) runSteamUpdate(ctx context.Context) error {
	dir := filepath.Join(s.cfg.SteamDir, steamClientDir)
	//nolint:gosec // G301: the game's user reads the client to copy it
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	version := strconv.FormatInt(time.Now().Unix(), 10)
	next := filepath.Join(dir, version)

	if current := s.steamClient(); current != "" {
		// A clone where the file system makes one: Steam then downloads only what changed.
		//nolint:gosec // G204: both paths are the station's own
		if out, err := exec.CommandContext(ctx, "cp", "-a", "--reflink=auto", current, next).CombinedOutput(); err != nil {
			_ = os.RemoveAll(next)
			return fmt.Errorf("copy the current client: %w: %s", err, out)
		}

		_ = os.Remove(filepath.Join(next, steamUpdatedMark))
	} else if err := os.Mkdir(next, 0o755); err != nil { //nolint:gosec // G301: as above
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, steamUpdateTimeout)
	defer cancel()

	const inside = "/client"

	id, err := s.runner.Run(ctx, ContainerSpec{
		Name:         s.cfg.ContainerPrefix + steamUpdatePrefix + version,
		Image:        s.cfg.Image,
		NetworkMode:  s.cfg.Steam.Network,
		DNS:          s.cfg.Steam.DNS,
		Unprivileged: true,
		User:         strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid()),
		SecurityOpts: s.cfg.Steam.securityOpts(),
		ShmSize:      steamShmSize,
		Mounts:       []Mount{{Source: next, Target: inside}},
		Entrypoint:   "/opt/pixel-cloud/steam-update.sh",
		Args:         []string{inside},
	})
	if err == nil {
		err = s.runner.Wait(ctx, id)
	}

	if err == nil {
		if _, statErr := os.Stat(filepath.Join(next, steamUpdatedMark)); statErr != nil {
			err = errors.New("steam-update.sh did not finish; see the container's log")
		}
	}

	if err != nil {
		_ = s.runner.Remove(context.WithoutCancel(ctx), s.cfg.ContainerPrefix+steamUpdatePrefix+version)
		_ = os.RemoveAll(next)

		return err
	}

	// The link is replaced at once: a session copies the version it read.
	link := filepath.Join(dir, "."+steamCurrent+"-"+version)
	if err := os.Symlink(version, link); err != nil {
		return err
	}

	if err := os.Rename(link, filepath.Join(dir, steamCurrent)); err != nil {
		_ = os.Remove(link)
		return err
	}

	s.removeOldSteamClients(dir, version)

	return nil
}

// removeOldSteamClients keeps the current version and the one before it, which a session may
// still be copying.
func (s *Service) removeOldSteamClients(dir, current string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	var versions []string

	for _, e := range entries {
		if _, err := strconv.ParseInt(e.Name(), 10, 64); err == nil && e.IsDir() && e.Name() != current {
			versions = append(versions, e.Name())
		}
	}

	// Names are Unix times of the same width: the newest sorts last.
	for i := 0; i+1 < len(versions); i++ {
		_ = os.RemoveAll(filepath.Join(dir, versions[i]))
	}
}

// prepareSteamSession gives the session its copies of the client and the library's runtimes — the
// spare made ahead when it is of the current ones, else copies made now (steam_ready.go) — makes
// the session's library of the game and the tools, and gives the mounts that put the client at
// /opt/steam, the session's library at the station's library's path and the runtimes' copies in
// it. The next session's copies are then made ahead.
func (s *Service) prepareSteamSession(ctx context.Context, sessionID, library string, appID uint32) ([]Mount, error) {
	client := s.steamClient()
	if client == "" {
		s.wantSteam()
		return nil, ErrSteamNotReady
	}

	runtimes := libraryRuntimes(library)
	sources, _ := s.runtimeSources(ctx, library, runtimes, false)

	dir, ok := s.takeSpare(sessionID, steamKey(library, client, sources))
	if !ok {
		var err error
		if dir, err = s.copySteam(ctx, sessionID, client, runtimes, sources); err != nil {
			return nil, err
		}
	}

	libraryMounts, err := s.sessionLibrary(dir, library, appID, runtimes)
	if err != nil {
		s.removeSteamSession(context.WithoutCancel(ctx), sessionID)
		return nil, err
	}

	s.makeSpareLater(library)

	common := filepath.Join(library, "steamapps", "common")

	mounts := append([]Mount{{Source: filepath.Join(dir, steamClientDir), Target: containerSteamDir}}, libraryMounts...)
	for _, name := range runtimes {
		mounts = append(mounts, Mount{Source: filepath.Join(dir, "runtime", name), Target: filepath.Join(common, name)})
	}

	return mounts, nil
}

// copySteam copies the client and the runtimes, each from its source, into the session directory
// name, as the game's user without a network. A copy that fails leaves nothing.
func (s *Service) copySteam(ctx context.Context, name, client string, runtimes []string, sources map[string]string) (string, error) {
	dir, err := s.makeSteamSessionDir(name, runtimes)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, steamCopyTimeout)
	defer cancel()

	uid, gid := s.gameUser()

	mounts := []Mount{{Source: client, Target: "/ref", ReadOnly: true}}
	for _, runtime := range runtimes {
		mounts = append(mounts, Mount{Source: sources[runtime], Target: "/library/" + runtime, ReadOnly: true})
	}

	mounts = append(mounts, Mount{Source: dir, Target: "/session"})

	id, err := s.runner.Run(ctx, ContainerSpec{
		Name:        s.cfg.ContainerPrefix + openerNamePrefix + "steam-" + strings.TrimPrefix(name, "."),
		Image:       s.cfg.Image,
		NetworkMode: NetworkNone,
		User:        strconv.Itoa(uid) + ":" + strconv.Itoa(gid),
		Locked:      true,
		Mounts:      mounts,
		Entrypoint:  "/opt/pixel-cloud/steam-copy.sh",
		Args:        runtimes,
	})
	if err == nil {
		err = s.runner.Wait(ctx, id)
	}

	if err == nil {
		if _, statErr := os.Stat(filepath.Join(dir, steamCopiedMark)); statErr != nil {
			err = errors.New("steam-copy.sh did not finish")
		}
	}

	if err != nil {
		s.removeSteamSession(context.WithoutCancel(ctx), name)
		return "", err
	}

	return dir, nil
}

// makeSteamSessionDir makes the session's directory and the ones its copies go to, all the
// station's and writable by the game's group: the copy fills them, and nothing in them can be
// put in their place before the session's mounts are made.
func (s *Service) makeSteamSessionDir(sessionID string, runtimes []string) (string, error) {
	sessions := filepath.Join(s.cfg.SteamDir, steamSessionsDir)
	if err := os.MkdirAll(sessions, 0o750); err != nil {
		return "", err
	}

	if s.separateGameUser() {
		if err := os.Chown(sessions, -1, s.cfg.GameGID); err != nil {
			return "", err
		}
	}

	dir := filepath.Join(sessions, sessionID)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}

	dirs := []string{dir, filepath.Join(dir, steamClientDir), filepath.Join(dir, "runtime")}
	for _, name := range runtimes {
		dirs = append(dirs, filepath.Join(dir, "runtime", name))
	}

	for _, d := range dirs {
		//nolint:gosec // G301: the directory is shared with the game user's group
		if err := os.Mkdir(d, 0o770); err != nil {
			return "", err
		}

		if !s.separateGameUser() {
			continue
		}

		if err := s.shareDir(d); err != nil { //coverage:ignore the group was given to the parent above, a folder just made takes it too
			return "", err
		}
	}

	return dir, nil
}

// removeSteamSession removes a session's copies: the game's user empties the directories it
// filled, then the station removes its own. Best effort; what stays is removed when the station
// starts.
func (s *Service) removeSteamSession(ctx context.Context, sessionID string) {
	if s.cfg.SteamDir == "" {
		return
	}

	dir := filepath.Join(s.cfg.SteamDir, steamSessionsDir, sessionID)
	if _, err := os.Lstat(dir); err != nil {
		return
	}

	if err := s.emptyAsGame(ctx, dir); err != nil {
		s.log.WarnContext(ctx, "failed to remove the session's Steam",
			slog.String(fieldSessionID, sessionID), slog.Any("error", err))
	}

	_ = os.RemoveAll(dir)
}

// removeSteamSessions removes the copies of sessions a stopped station left behind.
func (s *Service) removeSteamSessions(ctx context.Context) {
	if s.cfg.SteamDir == "" {
		return
	}

	entries, err := os.ReadDir(filepath.Join(s.cfg.SteamDir, steamSessionsDir))
	if err != nil {
		return
	}

	for _, e := range entries {
		s.removeSteamSession(ctx, e.Name())
	}
}

// emptyAsGame removes what is in dir as the game's user, who owns what its copy made.
func (s *Service) emptyAsGame(ctx context.Context, dir string) error {
	if !s.separateGameUser() {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, openerTimeout)
	defer cancel()

	id, err := s.runner.Run(ctx, ContainerSpec{
		Name:        s.cfg.ContainerPrefix + openerNamePrefix + "steam-rm-" + filepath.Base(dir),
		Image:       s.cfg.Image,
		NetworkMode: NetworkNone,
		User:        strconv.Itoa(s.cfg.GameUID) + ":" + strconv.Itoa(s.cfg.GameGID),
		Locked:      true,
		Mounts:      []Mount{{Source: dir, Target: "/session"}},
		Entrypoint:  "find",
		Args:        []string{"/session", "-mindepth", "1", "-delete"},
	})
	if err != nil {
		return err
	}

	return s.runner.Wait(ctx, id)
}
