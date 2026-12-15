package sessions

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

// openToStation gives the game's group, and so the station, what the game made closed to it
// in the player's directory. The game runs with umask 0007, but programs make some
// directories and files with a mode of their own: ~/.config, ~/.cache and ~/.local as 0700,
// Mesa's shader cache. Only their owner can open them, so a container does it as the game's
// user, with nothing but the player's directory. Best effort: what stays closed fails the
// upload or the next session, which report it.
func (s *Service) openToStation(ctx context.Context, userDir string) {
	if !s.separateGameUser() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, openerTimeout)
	defer cancel()

	log := s.log

	const dir = "/data"

	id, err := s.runner.Run(ctx, ContainerSpec{
		Name:        s.cfg.ContainerPrefix + openerNamePrefix + filepath.Base(userDir) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		Image:       s.cfg.Image,
		NetworkMode: NetworkNone,
		User:        strconv.Itoa(s.cfg.GameUID) + ":" + strconv.Itoa(s.cfg.GameGID),
		Locked:      true,
		Mounts:      []Mount{{Source: userDir, Target: dir}},
		Entrypoint:  "chmod",
		Args:        []string{"-R", "g+rwX", dir},
	})
	if err == nil {
		err = s.runner.Wait(ctx, id)
	}

	if err != nil {
		log.WarnContext(ctx, "failed to open the player's directory to the station",
			slog.String("user", filepath.Base(userDir)), slog.Any("error", err))
	}
}

// giveToGame makes the game's user the owner of everything in the player's directory. The
// station restores the player's copy as itself, and group access is not enough for the
// session: it brings the prefix template back with its modes and times, which only
// a file's owner may set. The station cannot give files away, so a container does it as root
// with nothing but the right to read directories and change owners, and nothing but the
// player's directory; links are changed themselves, never followed.
func (s *Service) giveToGame(ctx context.Context, userDir string) error {
	if !s.separateGameUser() {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, openerTimeout)
	defer cancel()

	const dir = "/data"

	id, err := s.runner.Run(ctx, ContainerSpec{
		Name:        s.cfg.ContainerPrefix + openerNamePrefix + filepath.Base(userDir) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		Image:       s.cfg.Image,
		NetworkMode: NetworkNone,
		User:        "0:0",
		Locked:      true,
		Caps:        []string{"CHOWN", "DAC_READ_SEARCH"},
		Mounts:      []Mount{{Source: userDir, Target: dir}},
		Entrypoint:  "chown",
		Args:        []string{"-R", "-h", strconv.Itoa(s.cfg.GameUID) + ":" + strconv.Itoa(s.cfg.GameGID), dir},
	})
	if err != nil {
		return err
	}

	return s.runner.Wait(ctx, id)
}

// makeUserDir makes the player's directory; with a separate game user it belongs to the
// game's group. users_dir itself stays the station's alone: only the player's directory is
// shared, and it is changed through a descriptor that does not follow links, so nothing the
// game prepared can turn the change onto another file.
func (s *Service) makeUserDir(dir string) error {
	if !s.separateGameUser() {
		return os.MkdirAll(dir, userDirPerm)
	}

	if err := os.MkdirAll(filepath.Dir(dir), 0o750); err != nil {
		return err
	}

	//nolint:gosec // G301: the directory is shared with the game user's group
	if err := os.Mkdir(dir, 0o770); err != nil && !os.IsExist(err) {
		return err
	}

	fd, err := openNoFollow(unix.AT_FDCWD, dir)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }()

	_, err = s.shareEntry(fd)

	return err
}

func (s *Service) shareDir(dir string) error {
	fd, err := openNoFollow(unix.AT_FDCWD, dir)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }()

	_, err = s.shareEntry(fd)

	return err
}

// shareWithGame gives the game's group read and write on what the station wrote in the
// player's directory, the restored copy of their data. Files the game made are its own and
// already in its group. The game may write in the directory, so every entry is opened
// relative to its parent without following links and changed through its descriptor: a
// link or an entry swapped meanwhile is skipped, never followed.
func (s *Service) shareWithGame(root string) error {
	if !s.separateGameUser() {
		return nil
	}

	fd, err := openNoFollow(unix.AT_FDCWD, root)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }()

	budget := maxSharedEntries

	return s.shareTree(fd, 0, &budget)
}

// The game may build any tree in the player's directory; the walk that shares it stops at
// these bounds instead of holding a descriptor per level without end. A Wine prefix is about
// twenty levels deep.
const (
	maxSharedDepth   = 64
	maxSharedEntries = 2_000_000
)

var errTreeTooLarge = errors.New("the player's directory is deeper or larger than a game makes it")

func (s *Service) shareTree(dirFD, depth int, budget *int) error {
	if depth > maxSharedDepth || *budget <= 0 {
		return errTreeTooLarge
	}

	*budget--

	isDir, err := s.shareEntry(dirFD)
	if err != nil || !isDir {
		return err
	}

	dup, err := unix.Dup(dirFD)
	if err != nil { //coverage:ignore the station out of descriptors
		return err
	}

	dir := os.NewFile(uintptr(dup), "")
	names, err := dir.Readdirnames(-1)
	_ = dir.Close()

	if err != nil { //coverage:ignore a directory opened for reading that fails to read
		return err
	}

	for _, name := range names {
		fd, err := openNoFollow(dirFD, name)
		if errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENXIO) {
			continue // a link, or gone meanwhile
		}

		if err != nil {
			return err
		}

		err = s.shareTree(fd, depth+1, budget)
		_ = unix.Close(fd)

		if err != nil {
			return err
		}
	}

	return nil
}

// shareEntry gives the game's group an open directory or regular file of the station's user
// and reports whether it is a directory: a directory the game made may hold files the station
// restored, so it is walked too. Other owners and other kinds of file are left as they are.
func (s *Service) shareEntry(fd int) (bool, error) {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil { //coverage:ignore fstat of a descriptor just opened
		return false, err
	}

	kind := st.Mode & unix.S_IFMT
	if int(st.Uid) != os.Getuid() || (kind != unix.S_IFDIR && kind != unix.S_IFREG) {
		return kind == unix.S_IFDIR, nil
	}

	if err := unix.Fchown(fd, -1, s.cfg.GameGID); err != nil {
		return false, err
	}

	if kind == unix.S_IFDIR {
		return true, unix.Fchmod(fd, unix.S_ISGID|0o770)
	}

	return false, unix.Fchmod(fd, (st.Mode&0o777)|0o660)
}

// openNoFollow opens name relative to dirFD without following a link in its last component
// and without blocking on a FIFO.
func openNoFollow(dirFD int, name string) (int, error) {
	return unix.Openat(dirFD, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
}
