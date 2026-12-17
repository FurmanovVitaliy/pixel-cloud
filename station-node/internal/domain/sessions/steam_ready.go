package sessions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// A steam session's copies of the client and the runtimes took seconds to make, after the player
// pressed play: the runtimes came from the library's disk whole. Two things take that off the
// player's wait.
//
// The station keeps its own copy of each runtime of the library, one per build, next to its
// client (steamRuntimesDir): a session clones it on the station's disk instead of copying the
// library's. The station makes it as its own user, closed to writes of the game's: no session
// changes what the next one copies.
//
// The station also makes the copies of the next session ahead, once a session has started: a
// spare session directory (steamSpare), which the next session of the same library, client and
// runtimes takes whole. It holds nothing of a player, and no session's container sees it.

const (
	// steamRuntimesDir holds the station's copies of the library's runtimes: <name>/<build>.
	steamRuntimesDir = "runtimes"
	// steamSpare is the session directory made ahead, in steamSessionsDir.
	steamSpare = ".spare"
	// appFullyInstalled is the StateFlags of an app Steam is not installing or updating.
	appFullyInstalled = "4"
)

var (
	buildIDPattern    = regexp.MustCompile(`(?m)^\s*"buildid"\s+"(\d+)"`)
	stateFlagsPattern = regexp.MustCompile(`(?m)^\s*"StateFlags"\s+"(\d+)"`)
)

// spareCopy is the state of the session directory made ahead. key names what it was made of;
// filling is set while one is being made, and again when one was asked for meanwhile: the client
// may have changed under the one being made.
type spareCopy struct {
	mu      sync.Mutex
	key     string
	ready   bool
	filling bool
	again   bool
	// library is the library of the last steam session, which the next spare is made for.
	library string
	// runtimes makes the station's copies of the runtimes one at a time.
	runtimes sync.Mutex
}

// libraryRuntimes are the Steam Linux Runtimes in the library's steamapps/common. The library's
// path is the owner's and may hold [ or *: it is read, not matched as a pattern. A library without
// the folder has none.
func libraryRuntimes(library string) []string {
	entries, _ := os.ReadDir(filepath.Join(library, "steamapps", "common"))

	var runtimes []string

	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "SteamLinuxRuntime") {
			runtimes = append(runtimes, e.Name())
		}
	}

	return runtimes
}

// runtimeBuilds gives each runtime of the library its build, from its app manifest. A runtime
// Steam is installing or updating, or one without a manifest, has none: it is copied from the
// library, as it is.
func runtimeBuilds(library string, runtimes []string) map[string]string {
	builds := map[string]string{}

	realLibrary, err := filepath.EvalSymlinks(library)
	if err != nil {
		return builds
	}

	apps, err := libraryApps(library, realLibrary)
	if err != nil {
		return builds
	}

	for _, app := range apps {
		if !slices.Contains(runtimes, app.installDir) {
			continue
		}

		data, err := readNoFollow(app.manifest)
		if err != nil { //coverage:ignore the manifest libraryApps just read, gone meanwhile
			continue
		}

		flags, build := stateFlagsPattern.FindSubmatch(data), buildIDPattern.FindSubmatch(data)
		if len(flags) == 2 && string(flags[1]) == appFullyInstalled && len(build) == 2 {
			builds[app.installDir] = string(build[1])
		}
	}

	return builds
}

// runtimeSources gives where a session copies each runtime from: the station's copy of its build,
// or the library's folder. With fill a missing copy of the station's is made first. all reports
// whether every runtime came from a copy of the station's.
func (s *Service) runtimeSources(ctx context.Context, library string, runtimes []string, fill bool) (sources map[string]string, all bool) {
	builds := runtimeBuilds(library, runtimes)
	sources = make(map[string]string, len(runtimes))
	all = true

	for _, name := range runtimes {
		sources[name] = filepath.Join(library, "steamapps", "common", name)

		build, ok := builds[name]
		if !ok {
			all = false
			continue
		}

		cached := filepath.Join(s.cfg.SteamDir, steamRuntimesDir, name, build)
		if _, err := os.Stat(cached); err != nil && fill {
			if err := s.copyRuntime(ctx, library, name, build); err != nil {
				s.log.WarnContext(ctx, "failed to keep a copy of the library's Steam runtime",
					slog.String("runtime", name), slog.Any("error", err))
			}
		}

		if _, err := os.Stat(cached); err != nil {
			all = false
			continue
		}

		sources[name] = cached
	}

	return sources, all
}

// copyRuntime makes the station's copy of one build of a library's runtime, as the station's own
// user and closed to writes of anyone else's, without the runtime's var/: what its users wrote.
// It is made aside and renamed into place: a copy in place is whole. The build before stays, a
// session may still be copying it; older ones go.
func (s *Service) copyRuntime(ctx context.Context, library, name, build string) error {
	s.spare.runtimes.Lock()
	defer s.spare.runtimes.Unlock()

	dir := filepath.Join(s.cfg.SteamDir, steamRuntimesDir, name)
	final := filepath.Join(dir, build)

	if _, err := os.Stat(final); err == nil {
		return nil
	}

	realLibrary, err := filepath.EvalSymlinks(library)
	if err != nil {
		return err
	}

	src := filepath.Join(library, "steamapps", "common", name)
	if libErr := inLibrary(realLibrary, src, true); libErr != nil {
		return libErr
	}

	//nolint:gosec // G301: the game's user reads the copy to copy it
	if dirErr := os.MkdirAll(dir, 0o755); dirErr != nil {
		return dirErr
	}

	tmp, err := os.MkdirTemp(dir, ".copy-")
	if err != nil {
		return err
	}

	defer func() { _ = os.RemoveAll(tmp) }()

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	args := []string{"-a", "--reflink=auto", "--no-preserve=ownership", "-t", tmp}

	for _, e := range entries {
		if e.Name() != "var" {
			args = append(args, filepath.Join(src, e.Name()))
		}
	}

	//nolint:gosec // G204: the paths are the station's and its library's
	if out, err := exec.CommandContext(ctx, "cp", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("copy %s: %w: %s", name, err, out)
	}

	// The library's files are its owner's, group-writable often: in the station's copy only the
	// station writes.
	//nolint:gosec // G204: the path is the station's own
	if out, err := exec.CommandContext(ctx, "chmod", "-R", "go-w", "--", tmp).CombinedOutput(); err != nil { //coverage:ignore the station's own copy, just made
		return fmt.Errorf("close %s: %w: %s", name, err, out)
	}

	//nolint:gosec // G302: the game's user reads the copy to copy it
	if err := os.Chmod(tmp, 0o755); err != nil { //coverage:ignore the station's own folder, just made
		return err
	}

	if err := os.Rename(tmp, final); err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	removeOldRuntimeBuilds(dir, build)

	return nil
}

// removeOldRuntimeBuilds keeps the build just made and the newest one before it: Steam's build ids
// only grow.
func removeOldRuntimeBuilds(dir, current string) {
	entries, err := os.ReadDir(dir)
	if err != nil { //coverage:ignore the folder a copy was just renamed into
		return
	}

	var builds []uint64

	for _, e := range entries {
		if build, err := strconv.ParseUint(e.Name(), 10, 64); err == nil && e.IsDir() && e.Name() != current {
			builds = append(builds, build)
		}
	}

	slices.Sort(builds)

	for i := 0; i+1 < len(builds); i++ {
		_ = os.RemoveAll(filepath.Join(dir, strconv.FormatUint(builds[i], 10)))
	}
}

// steamKey names what a session's copies are made of: the library, the client's version, and
// where each runtime comes from.
func steamKey(library, client string, sources map[string]string) string {
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}

	slices.Sort(names)

	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00%s", library, client)

	for _, name := range names {
		_, _ = fmt.Fprintf(h, "\x00%s=%s", name, sources[name])
	}

	return hex.EncodeToString(h.Sum(nil))
}

// takeSpare gives the session the spare session directory if it was made of what the session
// needs (key): it becomes the session's. False leaves the session to make its own; an ID that is
// not a session's names no directory and takes nothing.
func (s *Service) takeSpare(sessionID, key string) (string, bool) {
	if !sessionIDPattern.MatchString(sessionID) {
		return "", false
	}

	s.spare.mu.Lock()
	defer s.spare.mu.Unlock()

	if !s.spare.ready || s.spare.key != key {
		return "", false
	}

	sessions := filepath.Join(s.cfg.SteamDir, steamSessionsDir)
	dir := filepath.Join(sessions, sessionID)

	if err := os.Rename(filepath.Join(sessions, steamSpare), dir); err != nil {
		s.spare.ready = false
		return "", false
	}

	s.spare.ready = false

	return dir, true
}

// makeSpareLater makes a spare session directory for the library in the background; the station's
// copies of the runtimes it needs are made first. Asked while one is being made, it makes one again
// after, of the last library. A stopping service makes none.
func (s *Service) makeSpareLater(library string) {
	s.spare.mu.Lock()
	s.spare.library = library

	if s.spare.filling {
		s.spare.again = true
		s.spare.mu.Unlock()

		return
	}

	s.spare.filling = true
	s.spare.mu.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stopped || s.ctx == nil {
		s.spare.mu.Lock()
		s.spare.filling = false
		s.spare.mu.Unlock()

		return
	}

	s.wg.Go(func() {
		for {
			s.makeSpare(s.ctx, library)

			s.spare.mu.Lock()
			if !s.spare.again || s.ctx.Err() != nil {
				s.spare.filling, s.spare.again = false, false
				s.spare.mu.Unlock()

				return
			}

			s.spare.again, library = false, s.spare.library
			s.spare.mu.Unlock()
		}
	})
}

// makeSpare makes the spare session directory for the library, if the one there is not of the
// current client and runtimes. Only of the station's copies of the runtimes: the library's own
// folders change under it unseen.
func (s *Service) makeSpare(ctx context.Context, library string) {
	client := s.steamClient()
	if client == "" {
		return
	}

	runtimes := libraryRuntimes(library)

	sources, all := s.runtimeSources(ctx, library, runtimes, true)
	if !all || ctx.Err() != nil {
		return
	}

	key := steamKey(library, client, sources)

	s.spare.mu.Lock()
	if s.spare.ready && s.spare.key == key {
		s.spare.mu.Unlock()
		return
	}

	s.spare.ready = false
	s.spare.mu.Unlock()

	s.removeSteamSession(ctx, steamSpare)

	if _, err := s.copySteam(ctx, steamSpare, client, runtimes, sources); err != nil {
		if ctx.Err() == nil {
			s.log.WarnContext(ctx, "failed to make the next steam session's copies ahead", slog.Any("error", err))
		}

		return
	}

	s.spare.mu.Lock()
	s.spare.key, s.spare.ready = key, true
	s.spare.mu.Unlock()
}

// spareLibrary is the library of the last steam session, "" before any.
func (s *Service) spareLibrary() string {
	s.spare.mu.Lock()
	defer s.spare.mu.Unlock()

	return s.spare.library
}
