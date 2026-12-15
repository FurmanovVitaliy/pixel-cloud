package sessions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// deviceHost is the path on the station of a device passed to the container.
// Docker's form is host-path:container-path; a path with no colon is used as it is.
func deviceHost(device string) string {
	host, _, found := strings.Cut(device, ":")
	if found && strings.HasPrefix(host, "/") {
		return host
	}

	return device
}

// deviceGroups are the groups that may open the devices, for the game to open them too. The
// root group is left out: a device only root's group opens stays closed to the game.
func deviceGroups(devices []string) []string {
	var groups []string

	for _, device := range devices {
		info, err := os.Stat(deviceHost(device))
		if err != nil {
			continue
		}

		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Gid == 0 {
			continue
		}

		if gid := strconv.Itoa(int(stat.Gid)); !slices.Contains(groups, gid) {
			groups = append(groups, gid)
		}
	}

	return groups
}

// NetworkNone is the network mode that leaves the game without any network.
const NetworkNone = "none"

// socketDirPerm: the station and the game, through the directory's group, use the sockets.
const socketDirPerm = 0o770

// socketDir makes the directory the session's RTP sockets are bound in; it is mounted into
// the container alone, so the game sees no other session's sockets. Whatever reaches the
// sockets goes to the player, so the root directory must be the station's own and closed to
// others: a directory or a link someone else prepared is refused.
func (s *Service) socketDir(sessionID string) (string, error) {
	if err := privateDir(s.cfg.SocketDir); err != nil {
		return "", err
	}

	dir := filepath.Join(s.cfg.SocketDir, sessionID)
	// Only the station writes in the root, so what is there is a leftover of its own.
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}

	if err := os.Mkdir(dir, socketDirPerm); err != nil {
		return "", err
	}

	if s.separateGameUser() {
		// The sockets bound inside inherit the game's group and so let the game send.
		return dir, s.shareDir(dir)
	}

	return dir, os.Chmod(dir, socketDirPerm)
}

// privateDir makes dir with mode 0700 or checks that the existing one is a real directory of
// this process's user that nobody else may write in.
func privateDir(dir string) error {
	if dir == "" {
		return errors.New("no directory for the RTP sockets: set session.socket_dir")
	}

	if err := os.Mkdir(dir, 0o700); err == nil || !os.IsExist(err) {
		return err
	}

	info, err := os.Lstat(dir)
	if err != nil { //coverage:ignore the directory Mkdir just found, removed before it is looked at
		return err
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(stat.Uid) != os.Getuid() || info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s must be a directory of the station's user that others cannot write in", dir)
	}

	return nil
}

// named gives the paths of dir's entries whose names start with prefix and end with suffix, in
// the order of their names. dir is a path of the owner's, which may hold [ or *: it is read, never
// matched as a pattern. A directory that cannot be read has none.
func named(dir, prefix, suffix string) []string {
	entries, _ := os.ReadDir(dir)

	var paths []string

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), suffix) {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}

	return paths
}
