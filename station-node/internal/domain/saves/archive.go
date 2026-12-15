package saves

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// versionFile records, in the player's directory, the version of the copy the station last
// sent or received. It never leaves the station.
const versionFile = ".pixelcloud-saves-version"

// templateFile is the list of the session image's prefix template, sha256sum lines of paths
// inside the template, that the session leaves in the player's directory. It never
// leaves the station: the session writes it again.
const templateFile = ".pixelcloud-prefix-template"

// templatePrefix is where the template's files lie in the player's directory.
const templatePrefix = "prefixes/default/"

// maxTemplateBytes bounds the list: the game can write it, and a template is a few thousand
// files.
const maxTemplateBytes = 8 << 20

// ErrUnsafePath means an archive entry would land outside the player's directory.
var ErrUnsafePath = errors.New("saves: unsafe path in archive")

// ErrTooLarge means the archive unpacks to more than a player's directory can be.
var ErrTooLarge = errors.New("saves: archive unpacks too large")

// Limits of an unpacked copy: a player's directory is a few gigabytes at most, and a
// compressed copy from the hub must not fill the station's disk.
var (
	maxUnpackedBytes   int64 = 32 << 30
	maxUnpackedEntries       = 2_000_000
)

// signInFiles are where Steam keeps the player's sign-in, which travels apart from their data and
// only to a station the owner trusts; session — steamSignInFiles names them.
var signInFiles = []string{"steam/local.vdf", "steam/local.vdf.tmp", "steam/config/loginusers.vdf", "steam/config/config.vdf"}

// rebuiltDirs are left out of the copy whole: the session's logs, caches, the cache of Steam's
// web helper, which Steam makes again, megabytes of it each session, and Steam's appcache, which
// stays on the station. ibus's bus addresses
// and Steam's local IPC token are made again at each start too, closed (0700, 0600): a game still
// running in a paused session made them again after the station opened the directory, and the
// copy failed on them.
var rebuiltDirs = []string{"logs", ".cache", "steam/config/htmlcache", ".config/ibus", ".steam/steam.token", "steam/appcache"}

// excluded reports whether rel, a slash path inside the player's directory, is left out of the
// copy: things a session rebuilds by itself, the station's own marker and the Steam sign-in.
func excluded(rel string) bool {
	if rel == versionFile || rel == templateFile || slices.Contains(signInFiles, rel) {
		return true
	}

	for _, dir := range rebuiltDirs {
		if rel == dir || strings.HasPrefix(rel, dir+"/") {
			return true
		}
	}

	parts := strings.Split(rel, "/")

	return protonLock(parts) || steamCloud(parts) || shaderPrecache(rel)
}

// shaderPrecache: an Unreal Engine game's caches of its compiled shaders and pipelines, kept in
// its folder of the Windows user's AppData or of ProgramData (885 MB of Hogwarts Legacy's, a
// hundred of Sea of Thieves'). The game makes them again, on the station's shared shader cache.
func shaderPrecache(rel string) bool {
	return strings.HasSuffix(rel, ".upsoprecache") || strings.HasSuffix(rel, ".ushaderprecache")
}

// protonLock: prefixes/<game>/pfx.lock and steam/compatdata/<app>/pfx.lock, a lock of the Proton run
// that wrote the prefix; and steam/compatdata/<app>/config_info, what Proton built the prefix's
// Wine libraries with. Without it Proton builds them again, which it must: the copy leaves them
// out (protonRebuilds).
func protonLock(parts []string) bool {
	switch len(parts) {
	case 3:
		return parts[0] == "prefixes" && parts[2] == "pfx.lock"
	case 4:
		return strings.Join(parts[:2], "/") == "steam/compatdata" && (parts[3] == "pfx.lock" || parts[3] == "config_info")
	default:
		return false
	}
}

// protonTracked is where Proton lists, in a Steam prefix, the files it put there itself.
const protonTracked = "tracked_files"

// readProtonTracked reads the lists of the Steam prefixes in dir: the slash paths, in the
// player's directory, of the files Proton put in them. The game can write a list, so a false
// one only costs its own player's copy, and only of Proton's own files (protonRebuilds).
func readProtonTracked(dir string) map[string]bool {
	apps, err := os.ReadDir(filepath.Join(dir, "steam", "compatdata"))
	if err != nil {
		return nil
	}

	tracked := map[string]bool{}

	for _, app := range apps {
		readProtonList(filepath.Join(dir, "steam", "compatdata", app.Name(), protonTracked), "steam/compatdata/"+app.Name()+"/pfx/", tracked)
	}

	return tracked
}

// readProtonList adds the files of one list to tracked, under prefix.
func readProtonList(path, prefix string, tracked map[string]bool) {
	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(io.LimitReader(f, maxTemplateBytes))
	for sc.Scan() {
		if name := strings.TrimSpace(sc.Text()); name != "" && !strings.HasSuffix(name, "/") {
			tracked[prefix+name] = true
		}
	}
}

// wineLibDirs are where Proton's Wine keeps its own libraries, the ends of the links a prefix has
// to them, as Proton tells them (file_is_wine_builtin_dll).
var wineLibDirs = []string{
	"/lib/wine/i386-unix", "/lib/wine/i386-windows", "/lib/wine/x86_64-unix", "/lib/wine/x86_64-windows",
	"/lib/wine/aarch64-unix", "/lib/wine/aarch64-windows", "/lib/wine", "/lib/wine/fakedlls",
	"/lib64/wine", "/lib64/wine/fakedlls", "/lib64/wine/x86_64-unix", "/lib64/wine/x86_64-windows",
}

// protonEachStart are the libraries Proton copies into a prefix's windows/system32 and
// windows/syswow64 at every start (setup_prefix), over whatever is there: DXVK, vkd3d-proton,
// Wine's Direct3D in their place, NVAPI, NVIDIA's DLSS from the driver, OpenVR's, AMD's and ICU.
var protonEachStart = []string{
	"d3d8.dll", "d3d9.dll", "d3d10.dll", "d3d10_1.dll", "d3d10core.dll", "d3d11.dll", "d3d12.dll", "d3d12core.dll", "dxgi.dll",
	"nvapi.dll", "nvapi64.dll", "nvofapi64.dll", "_nvngx.dll", "nvngx.dll", "nvngx_update.exe",
	"openvr_api_dxvk.dll", "amdxcffx64.dll", "icuin68.dll", "icuuc68.dll", "icudt68.dll",
}

// protonRebuilds reports whether a file Proton put in a Steam prefix (rel, at path; link for a
// link) is one it puts there again at the next start: Wine's own libraries, linked or copied,
// which it brings back when the prefix's config_info is gone, and what it copies at every start:
// Steam's files in Program Files (x86)/Steam, the graphics libraries of protonEachStart,
// OpenVR's and OpenXR's files and Intel's extension. Windows of three games' prefixes were most of
// a player's copy, gigabytes unpacked, and no longer fitted the players' tmpfs.
// A library a game put in place of Wine's is the game's and stays.
func protonRebuilds(path, rel, link string, info fs.FileInfo) bool {
	if parts := strings.Split(rel, "/"); len(parts) > 5 && parts[4] == "drive_c" && protonCopiesEachStart(parts[5:]) {
		return true
	}

	if info.Mode()&fs.ModeSymlink != 0 {
		dir := filepath.Dir(link)

		return slices.ContainsFunc(wineLibDirs, func(end string) bool { return strings.HasSuffix(dir, end) })
	}

	return wineBuiltin(path)
}

// protonCopiesEachStart reports whether the path inside drive_c, in parts, is one Proton copies
// at every start.
func protonCopiesEachStart(parts []string) bool {
	switch {
	case parts[0] == "vrclient" || parts[0] == "openxr":
		return true
	case len(parts) > 2 && parts[0] == "Program Files (x86)" && parts[1] == "Steam":
		return true
	case len(parts) == 3 && parts[0] == "windows" && (parts[1] == "system32" || parts[1] == "syswow64"):
		return slices.Contains(protonEachStart, strings.TrimSuffix(parts[2], ".debug"))
	default:
		return strings.EqualFold(strings.Join(parts, "/"), "windows/system32/driverstore/filerepository/igd_faux.inf_1/igdext64.dll")
	}
}

// wineBuiltin reports whether the file at path is a library of Wine's own: Wine marks its
// libraries after their DOS header.
func wineBuiltin(path string) bool {
	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	f, err := os.Open(path)
	if err != nil { //coverage:ignore the disk failing under the station
		return false
	}
	defer func() { _ = f.Close() }()

	tag := make([]byte, 20)
	if _, err := f.ReadAt(tag, 0x40); err != nil {
		return false
	}

	return bytes.HasPrefix(tag, []byte("Wine builtin DLL")) || bytes.HasPrefix(tag, []byte("Wine placeholder DLL"))
}

// steamCloud: steam/userdata/<account>/<app>/remote and its remotecache.vdf, Steam Cloud's files,
// which the next session's Steam downloads from Steam Cloud as on a new PC. The cache
// goes with them: kept alone, it would tell Steam the files were deleted.
func steamCloud(parts []string) bool {
	if len(parts) < 5 || parts[0] != "steam" || parts[1] != "userdata" {
		return false
	}

	return parts[4] == "remote" || (len(parts) == 5 && parts[4] == "remotecache.vdf")
}

// readTemplate reads the list of the prefix template the session left in dir: the sha256 of
// each template file, by its slash path in the player's directory. Without a list nothing is
// left out. The game can write the list, so a false one only costs its own player's copy.
func readTemplate(dir string) map[string]string {
	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	f, err := os.Open(filepath.Join(dir, templateFile))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	sums := map[string]string{}

	sc := bufio.NewScanner(io.LimitReader(f, maxTemplateBytes))
	for sc.Scan() {
		sum, path, ok := strings.Cut(sc.Text(), "  ")
		if !ok || len(sum) != sha256.Size*2 || !strings.HasPrefix(path, "./") {
			continue
		}

		sums[templatePrefix+strings.TrimPrefix(path, "./")] = sum
	}

	return sums
}

// sameAsTemplate reports whether the file at path is byte for byte the template's.
func sameAsTemplate(path, sum string) bool {
	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	f, err := os.Open(path)
	if err != nil { //coverage:ignore the disk failing under the station
		return false
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil { //coverage:ignore the disk failing under the station
		return false
	}

	return hex.EncodeToString(h.Sum(nil)) == sum
}

// Pack writes the player's directory as a gzip-compressed tar to w. Files of the player's
// prefix that are still the session image's template are left out: the session brings them
// back; so are the files Proton puts again in a Steam prefix.
func Pack(dir string, w io.Writer) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	rebuilt := rebuilt{template: readTemplate(dir), proton: readProtonTracked(dir)}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		return packEntry(tw, dir, rebuilt, path, d, err)
	})
	if err != nil {
		return err
	}

	if err := tw.Close(); err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	return gz.Close()
}

// rebuilt is what a session brings back into the player's directory: the prefix template's
// files, by their sums, and the files Proton put in the Steam prefixes.
type rebuilt struct {
	template map[string]string
	proton   map[string]bool
}

// packEntry adds one entry of the walk of dir to the archive.
func packEntry(tw *tar.Writer, dir string, rebuilt rebuilt, path string, d fs.DirEntry, err error) error {
	if err != nil {
		return err
	}

	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == "." {
		return err
	}

	rel = filepath.ToSlash(rel)
	if excluded(rel) {
		if d.IsDir() {
			return filepath.SkipDir
		}

		return nil
	}

	info, err := d.Info()
	if err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	link, keep, err := entryLink(path, rel, info, rebuilt)
	if err != nil || !keep {
		return err
	}

	hdr, err := tar.FileInfoHeader(info, link)
	if err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	hdr.Name = rel
	if writeHeaderErr := tw.WriteHeader(hdr); writeHeaderErr != nil { //coverage:ignore the disk failing under the station
		return writeHeaderErr
	}

	if !info.Mode().IsRegular() {
		return nil
	}

	return copyFile(tw, path)
}

// entryLink is the link target of a symlink entry; keep is false for an entry that stays
// out: a file the same as in the template, one Proton puts back, or a socket, fifo or device.
func entryLink(path, rel string, info fs.FileInfo, rebuilt rebuilt) (link string, keep bool, err error) {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		if link, err = os.Readlink(path); err != nil { //coverage:ignore the disk failing under the station
			return "", false, err
		}

		if rebuilt.proton[rel] && protonRebuilds(path, rel, link, info) {
			return "", false, nil
		}
	case info.Mode().IsRegular():
		if sum, ok := rebuilt.template[rel]; ok && sameAsTemplate(path, sum) {
			return "", false, nil
		}

		if rebuilt.proton[rel] && protonRebuilds(path, rel, "", info) {
			return "", false, nil
		}
	case info.IsDir():
	default:
		return "", false, nil // sockets, fifos and devices are not data
	}

	return link, true, nil
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)

	return n, err
}

// copyFile copies the file at path into the archive.
func copyFile(tw *tar.Writer, path string) error {
	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	_, err = io.Copy(tw, f)

	return err
}

// Unpack replaces the player's directory with the copy read from r. The copy is unpacked
// beside the directory first, so a broken copy leaves the directory as it was; then the
// directory's own parts are swapped for the copy's, keeping only what the copy leaves out.
func Unpack(r io.Reader, dir string) error {
	own := ownSignIn(dir)

	staging, err := os.MkdirTemp(filepath.Dir(dir), "."+filepath.Base(dir)+".restore-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()

	if extractErr := extract(r, staging); extractErr != nil {
		return extractErr
	}

	//nolint:gosec // G301: save directories keep the usual 0755 mode of the game's files
	if mkdirAllErr := os.MkdirAll(dir, 0o755); mkdirAllErr != nil { //coverage:ignore the disk failing under the station
		return mkdirAllErr
	}

	entries, err := os.ReadDir(dir)
	if err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	for _, e := range entries {
		if !excluded(e.Name()) {
			if removeAllErr := os.RemoveAll(filepath.Join(dir, e.Name())); removeAllErr != nil { //coverage:ignore the disk failing under the station
				return removeAllErr
			}
		}
	}

	restored, err := os.ReadDir(staging)
	if err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	for _, e := range restored {
		if excluded(e.Name()) { //coverage:ignore extract never makes an entry under such a name
			continue // extract never makes one; kept as a second guard
		}

		if err := os.Rename(filepath.Join(staging, e.Name()), filepath.Join(dir, e.Name())); err != nil { //coverage:ignore the disk failing under the station
			return err
		}
	}

	if err := dropCopySignIn(dir); err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	return putSignIn(dir, own)
}

// dropCopySignIn takes out whatever a copy left under the sign-in's names: the names are checked
// as the archive spells them, and a copy could still reach them through a link it made in place
// of steam or steam/config to a directory of its own. The game never makes either a
// link; a copy that does loses it.
func dropCopySignIn(dir string) error {
	for _, d := range []string{"steam", "steam/config"} {
		path := filepath.Join(dir, filepath.FromSlash(d))

		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		if err != nil { //coverage:ignore the disk failing under the station
			return err
		}

		if !info.IsDir() {
			if rmErr := os.Remove(path); rmErr != nil { //coverage:ignore the disk failing under the station
				return rmErr
			}

			return nil
		}
	}

	root, err := os.OpenRoot(dir)
	if err != nil { //coverage:ignore the disk failing under the station
		return err
	}
	defer func() { _ = root.Close() }()

	for _, name := range signInFiles {
		if rmErr := root.Remove(name); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) { //coverage:ignore the disk failing under the station
			return rmErr
		}
	}

	return nil
}

// ownSignIn reads the Steam sign-in the station keeps in the player's directory, which no copy
// carries; nil without local.vdf.
// The game writes the directory: it is read through os.Root, no link leads out.
func ownSignIn(dir string) map[string][]byte {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()

	files := map[string][]byte{}

	for _, name := range signInFiles {
		if data, readErr := readSmall(root, name); readErr == nil {
			files[name] = data
		}
	}

	if _, ok := files["steam/local.vdf"]; !ok {
		return nil
	}

	return files
}

// putSignIn puts the station's own sign-in back over whatever a copy brought.
func putSignIn(dir string, files map[string][]byte) error {
	if files == nil {
		return nil
	}

	root, err := os.OpenRoot(dir)
	if err != nil { //coverage:ignore the disk failing under the station
		return err
	}
	defer func() { _ = root.Close() }()

	for _, d := range []string{"steam", "steam/config"} {
		if mkErr := root.Mkdir(d, 0o770); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) { //coverage:ignore the disk failing under the station
			return mkErr
		}
	}

	for _, name := range signInFiles {
		data, ok := files[name]
		if !ok {
			if rmErr := root.Remove(name); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) { //coverage:ignore the disk failing under the station
				return rmErr
			}

			continue
		}

		f, openErr := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o660)
		if openErr != nil { //coverage:ignore the disk failing under the station
			return openErr
		}

		_, writeErr := f.Write(data)
		if closeErr := f.Close(); writeErr == nil {
			writeErr = closeErr
		}

		if writeErr != nil { //coverage:ignore the disk failing under the station
			return writeErr
		}
	}

	return nil
}

// maxSignInFile bounds a file of the sign-in the station keeps.
const maxSignInFile = 1 << 20

func readSmall(root *os.Root, name string) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	if info, statErr := f.Stat(); statErr != nil || !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}

	data, err := io.ReadAll(io.LimitReader(f, maxSignInFile+1))
	if err == nil && len(data) > maxSignInFile {
		err = fs.ErrInvalid
	}

	return data, err
}

// extract writes the archive into root, refusing any entry that would land outside it,
// directly or through a symbolic link the archive made earlier.
func extract(r io.Reader, root string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()

	// Where a copy breaks tells a broken copy from a broken read: a restore failed once on a copy
	// that the next restore, seconds later, unpacked whole.
	unpacked := &countingReader{r: gz}
	tr := tar.NewReader(unpacked)

	var total int64

	entries := 0
	last := ""

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("entry %d of the copy, after %q, read to byte %d: %w", entries+1, last, unpacked.n, err)
		}

		last = hdr.Name

		entries++
		if entries > maxUnpackedEntries {
			return ErrTooLarge
		}

		target, err := safeJoin(root, hdr.Name)
		if err != nil {
			return err
		}
		// What a copy leaves out belongs to this station: an entry under such a name, a
		// link named like the version marker above all, is never taken from a copy. Nor is the
		// Steam sign-in: a station the owner does not trust seals the copies of its sessions and
		// could slip one of its own into them.
		if excluded(filepath.ToSlash(filepath.Clean(filepath.FromSlash(hdr.Name)))) {
			continue
		}

		//nolint:gosec // G115: Perm keeps only the permission bits
		mode := fs.FileMode(hdr.Mode).Perm()
		if err := writeEntry(tr, hdr, target, mode, &total); err != nil {
			return err
		}
	}
}

// writeEntry writes one entry of the archive at target; total counts the bytes written so
// far, and a file that takes it over maxUnpackedBytes is ErrTooLarge.
func writeEntry(tr *tar.Reader, hdr *tar.Header, target string, mode fs.FileMode, total *int64) error {
	if hdr.Typeflag == tar.TypeReg || hdr.Typeflag == tar.TypeSymlink {
		// An entry the archive wrote under the same name before, a link above all, is
		// replaced rather than written through.
		if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	switch hdr.Typeflag {
	case tar.TypeDir:
		if err := os.MkdirAll(target, mode|0o700); err != nil {
			return err
		}
	case tar.TypeReg:
		return writeFile(tr, target, mode, total)
	case tar.TypeSymlink:
		// Wine prefixes link their drives (dosdevices/z: -> /); the links are kept as
		// they are, and nothing is ever written through one (safeJoin).
		//nolint:gosec // G301: save directories keep the usual 0755 mode of the game's files
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //coverage:ignore the disk failing under the station
			return err
		}

		if err := os.Symlink(hdr.Linkname, target); err != nil { //coverage:ignore the disk failing under the station
			return err
		}
	default:
		// other kinds of entries are not data
	}

	return nil
}

// writeFile writes the archive's current file at target; see writeEntry for total.
func writeFile(tr *tar.Reader, target string, mode fs.FileMode, total *int64) error {
	//nolint:gosec // G301: save directories keep the usual 0755 mode of the game's files
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o600)
	if err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	n, copyErr := io.Copy(f, io.LimitReader(tr, maxUnpackedBytes-*total+1))

	*total += n
	if copyErr == nil && *total > maxUnpackedBytes {
		copyErr = ErrTooLarge
	}

	closeErr := f.Close()

	if copyErr != nil {
		return copyErr
	}

	return closeErr
}

// safeJoin joins name to root and checks that it stays inside root and that no existing
// part of the path is a symbolic link.
func safeJoin(root, name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %s", ErrUnsafePath, name)
	}

	target := filepath.Join(root, clean)
	parts := strings.Split(clean, string(filepath.Separator))

	cur := root
	for _, p := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, p)

		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}

		if err != nil { //coverage:ignore the disk failing under the station
			return "", err
		}

		if info.Mode()&fs.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: %s goes through a link", ErrUnsafePath, name)
		}
	}

	return target, nil
}
