package sessions

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// A steam session gets a library of its own: the game and the library's tools — the
// Steam Linux Runtimes, Proton, Steamworks Shared — and nothing else of the station's library.
// Each is an overlay of the station's copy with the session's writable layer above: Steam writes
// its app state, updates and shader caches there, the station's library stays as it was, and the
// container sees none of its other games. Steam keeps a library it can write to; the layers go
// with the session.

// errNotInLibrary: the game's app manifest is not in the station's library.
var errNotInLibrary = errors.New("the game is not in the station's Steam library")

// errOutsideLibrary: a path of the station's library is a link, or leads out of it. Older sessions
// wrote into the library as the game's user, and a link there would make the
// station mount or read any of the host's paths for the next session.
var errOutsideLibrary = errors.New("a path of the station's Steam library is a link or leads out of it")

// inLibrary checks a path of the station's library before the station mounts or reads it: no link
// at its end, of the kind wanted (a directory or a regular file), and, every link resolved, still
// in the library. Missing is os.ErrNotExist.
func inLibrary(realLibrary, path string, dir bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}

	if info.Mode()&os.ModeSymlink != 0 || info.IsDir() != dir || (!dir && !info.Mode().IsRegular()) {
		return fmt.Errorf("%w: %s", errOutsideLibrary, path)
	}

	resolved, err := filepath.EvalSymlinks(path)
	if err != nil { //coverage:ignore the path Lstat just found, not a link, removed meanwhile
		return err
	}

	if !strings.HasPrefix(resolved, realLibrary+string(filepath.Separator)) {
		return fmt.Errorf("%w: %s", errOutsideLibrary, path)
	}

	return nil
}

// libraryApp is an app of a Steam library: its id and its folder under steamapps/common.
type libraryApp struct {
	id         uint32
	installDir string
	manifest   string
}

var installDirPattern = regexp.MustCompile(`(?m)^\s*"installdir"\s+"([^"]+)"`)

// libraryApps reads the app manifests of a Steam library; a manifest that is a link, or not in
// the library, is left out.
func libraryApps(library, realLibrary string) ([]libraryApp, error) {
	manifests := named(filepath.Join(library, "steamapps"), "appmanifest_", ".acf")

	apps := make([]libraryApp, 0, len(manifests))

	for _, path := range manifests {
		id, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "appmanifest_"), ".acf"), 10, 32)
		if err != nil {
			continue
		}

		if inLibrary(realLibrary, path, false) != nil {
			continue
		}

		data, err := readNoFollow(path)
		if err != nil {
			return nil, err
		}

		m := installDirPattern.FindSubmatch(data)
		if len(m) < 2 || !safeName(string(m[1])) {
			continue
		}

		apps = append(apps, libraryApp{id: uint32(id), installDir: string(m[1]), manifest: path})
	}

	return apps, nil
}

// steamTool reports whether the app is one of Steam's tools a game may run with.
func steamTool(installDir string) bool {
	return strings.HasPrefix(installDir, "SteamLinuxRuntime") || strings.HasPrefix(installDir, "Proton") ||
		installDir == "Steamworks Shared"
}

// safeName is a folder name that stays one component and fits overlayfs's options: lowerdir and
// the others are separated by commas and colons.
func safeName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/,:\x00")
}

// sessionLibrary makes the session's library in dir/library and gives its mounts: the library at
// the station's library's path, the game and the tools as overlays in it. The runtimes are the
// session's copies already (copied): their folders are only made, the copies are mounted on them.
func (s *Service) sessionLibrary(dir, library string, appID uint32, copied []string) ([]Mount, error) {
	if strings.ContainsAny(library+dir, ",:") {
		return nil, fmt.Errorf("an overlay cannot take a path with a comma or a colon: %q, %q", library, dir)
	}

	realLibrary, err := filepath.EvalSymlinks(library)
	if err != nil {
		return nil, err
	}

	apps, err := libraryApps(library, realLibrary)
	if err != nil {
		return nil, err
	}

	chosen, err := gameAndTools(apps, appID)
	if err != nil {
		return nil, err
	}

	root := filepath.Join(dir, "library")
	steamapps := filepath.Join(root, "steamapps")

	if dirsErr := s.makeSessionDirs(root, steamapps, filepath.Join(steamapps, "common")); dirsErr != nil {
		return nil, dirsErr
	}

	if markErr := s.copyMarker(library, realLibrary, root); markErr != nil {
		return nil, markErr
	}

	mounts := []Mount{{Source: root, Target: library}}

	for i, app := range chosen {
		mount, appErr := s.appMount(dir, library, realLibrary, app, "app-"+strconv.Itoa(i), slices.Contains(copied, app.installDir))
		if appErr != nil {
			return nil, appErr
		}

		if mount != nil {
			mounts = append(mounts, *mount)
		}
	}

	cache, err := s.shaderCache(dir, library, realLibrary, appID)
	if err != nil || cache == nil {
		return mounts, err
	}

	return append(mounts, *cache), nil
}

// copyMarker copies the library's marker, which Steam knows the library by, into the session's;
// the copy is the session's, Steam may rewrite it. A library without one has none.
func (s *Service) copyMarker(library, realLibrary, root string) error {
	marker := filepath.Join(library, "libraryfolder.vdf")

	err := inLibrary(realLibrary, marker, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	return s.copyShared(marker, filepath.Join(root, "libraryfolder.vdf"))
}

// appMount puts the app's manifest and folder in the session's library and gives the overlay of
// the station's folder; nil for a folder not installed yet, which Steam makes in the session's
// library, and for a runtime the session has a copy of, which the caller mounts.
func (s *Service) appMount(dir, library, realLibrary string, app libraryApp, layerName string, copied bool) (*Mount, error) {
	steamapps := filepath.Join(dir, "library", "steamapps")
	if err := s.copyShared(app.manifest, filepath.Join(steamapps, filepath.Base(app.manifest))); err != nil {
		return nil, err
	}

	if err := s.makeSessionDirs(filepath.Join(steamapps, "common", app.installDir)); err != nil {
		return nil, err
	}

	if copied {
		return nil, nil //nolint:nilnil // the caller mounts the session's copy
	}

	lower := filepath.Join(library, "steamapps", "common", app.installDir)
	if err := inLibrary(realLibrary, lower, true); errors.Is(err, os.ErrNotExist) {
		return nil, nil //nolint:nilnil // nothing of the station's to lay the session's layer over
	} else if err != nil {
		return nil, err
	}

	layer, err := s.overlayLayer(dir, layerName)
	if err != nil {
		return nil, err
	}

	return &Mount{Source: lower, Target: lower, Overlay: layer}, nil
}

// gameAndTools are the apps of the session's library: the game and Steam's tools.
func gameAndTools(apps []libraryApp, appID uint32) ([]libraryApp, error) {
	chosen := make([]libraryApp, 0, len(apps))
	found := false

	for _, app := range apps {
		found = found || app.id == appID
		if app.id == appID || steamTool(app.installDir) {
			chosen = append(chosen, app)
		}
	}

	if !found {
		return nil, errNotInLibrary
	}

	return chosen, nil
}

// shaderCache is the overlay of the game's shader cache, which saves the session compiling it
// again; what the session adds stays above. Nil when the library has none.
func (s *Service) shaderCache(dir, library, realLibrary string, appID uint32) (*Mount, error) {
	id := strconv.FormatUint(uint64(appID), 10)

	cache := filepath.Join(library, "steamapps", "shadercache", id)
	if err := inLibrary(realLibrary, cache, true); errors.Is(err, os.ErrNotExist) {
		return nil, nil //nolint:nilnil // no cache, no mount
	} else if err != nil {
		return nil, err
	}

	caches := filepath.Join(dir, "library", "steamapps", "shadercache")
	if err := s.makeSessionDirs(caches, filepath.Join(caches, id)); err != nil {
		return nil, err
	}

	layer, err := s.overlayLayer(dir, "shadercache")
	if err != nil {
		return nil, err
	}

	return &Mount{Source: cache, Target: cache, Overlay: layer}, nil
}

// overlayLayer makes the writable layer of one overlay in dir/overlay/<name>.
func (s *Service) overlayLayer(dir, name string) (*Overlay, error) {
	base := filepath.Join(dir, "overlay", name)
	layer := &Overlay{Upper: filepath.Join(base, "upper"), Work: filepath.Join(base, "work")}

	if err := s.makeSessionDirs(filepath.Join(dir, "overlay"), base, layer.Upper, layer.Work); err != nil {
		return nil, err
	}

	return layer, nil
}

// makeSessionDirs makes each directory that is not there yet, the station's and writable by the
// game's group, as makeSteamSessionDir does.
func (s *Service) makeSessionDirs(dirs ...string) error {
	for _, d := range dirs {
		//nolint:gosec // G301: the directory is shared with the game user's group
		if err := os.Mkdir(d, 0o770); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}

			return err
		}

		if s.separateGameUser() {
			if err := s.shareDir(d); err != nil {
				return err
			}
		}
	}

	return nil
}

// copyShared copies a file of the station's library into the session's, the game's group's to
// write.
func (s *Service) copyShared(src, dst string) error {
	in, err := openRegularNoFollow(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o660) //nolint:gosec // G304: in the session's own directory
	if err != nil {
		return err
	}

	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}

	if err == nil && s.separateGameUser() {
		err = s.shareDir(dst)
	}

	return err
}

// openRegularNoFollow opens a regular file without following a link at its end.
func openRegularNoFollow(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0) //nolint:gosec // G304: checked by inLibrary
	if err != nil {
		return nil, err
	}

	if info, statErr := f.Stat(); statErr != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%w: %s", errOutsideLibrary, path)
	}

	return f, nil
}

func readNoFollow(path string) ([]byte, error) {
	f, err := openRegularNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	return io.ReadAll(f)
}
