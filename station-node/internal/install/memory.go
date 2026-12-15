package install

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The players' data lives in memory: nothing of a player stays on the disk of the
// PC that runs their game, not even after a crash. The station uploads it to the hub before
// the volume goes, as systemd stops the station first.

// memorySize is a tmpfs size: bytes with an optional K, M or G, or a share of the memory.
var memorySize = regexp.MustCompile(`^[1-9]\d*([kKmMgG]|%)?$`)

// defaultMemory caps the players' data at a quarter of the memory; it takes only what is used.
const defaultMemory = "25%"

// checkMemory refuses a size tmpfs would not take; "off" keeps the data on disk.
func checkMemory(size string) error {
	if size == "off" || memorySize.MatchString(size) {
		return nil
	}

	return errors.New(`the players' data memory: a size such as 4G or 25%, or "off"`)
}

// mountUnit is the systemd unit name of a mount on dir, as systemd-escape --path names it.
func mountUnit(dir string) string {
	dir = strings.Trim(filepath.Clean(dir), "/")

	var b strings.Builder

	for i := range len(dir) {
		c := dir[i]
		switch {
		case c == '/':
			b.WriteByte('-')
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == ':',
			c == '.' && i > 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, `\x%02x`, c)
		}
	}

	if b.Len() == 0 {
		return "-.mount"
	}

	return b.String() + ".mount"
}

// noSwap reports whether the kernel keeps a tmpfs out of swap on request (noswap, Linux 6.4).
func noSwap(release string) bool {
	parts := strings.SplitN(release, ".", 3)
	if len(parts) < 2 {
		return false
	}

	major, err1 := strconv.Atoi(parts[0])

	minor, err2 := strconv.Atoi(strings.TrimLeftFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' }))
	if err1 != nil || err2 != nil {
		return false
	}

	return major > 6 || major == 6 && minor >= 4
}

// usersInMemory mounts a tmpfs of size on the players' data directory, owned by the station's
// user, for every boot. Data already on disk there would only be hidden, so it is refused;
// a swap would write the volume to disk, so the volume stays out of it where the kernel can.
func (h *Host) usersInMemory(dir, size string) error {
	if size == "off" {
		return nil
	}

	if !h.check("mountpoint", "-q", h.path(dir)) {
		if entries, err := os.ReadDir(h.path(dir)); err == nil && len(entries) > 0 {
			return fmt.Errorf("%s holds players' data on disk, which the memory volume would only hide: move or delete it, or install with -users-memory off", dir)
		}
	}

	options := "mode=0750,uid=%s,gid=%s,size=%s,nosuid,nodev"
	if release, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil && noSwap(strings.TrimSpace(string(release))) {
		options += ",noswap"
	} else {
		h.say("warning: this kernel cannot keep the players' data out of the swap (Linux 6.4 and later can); without a swap, or with an encrypted one, it stays off the disk")
	}

	uid, gid := "0", "0"
	if u, err := user.Lookup(serviceUser); err == nil {
		uid, gid = u.Uid, u.Gid
	} else if !h.DryRun {
		return err
	}

	unit := fmt.Sprintf(`# The players' data in memory: nothing of a player stays on this PC's disk.
[Unit]
Description=PixelCloud players' data in memory
Before=%[1]s.service

[Mount]
What=tmpfs
Where=%[2]s
Type=tmpfs
Options=%[3]s

[Install]
RequiredBy=%[1]s.service
`, serviceName, filepath.Clean(dir), fmt.Sprintf(options, uid, gid, size))

	name := mountUnit(dir)
	if err := h.writeFile("/etc/systemd/system/"+name, []byte(unit), 0o644); err != nil {
		return err
	}

	if err := h.run("systemctl", "daemon-reload"); err != nil {
		return err
	}

	return h.run("systemctl", "enable", "--now", name)
}

// usersOnDiskAgain removes the mount, if there is one; what was in it is gone.
func (h *Host) usersOnDiskAgain(dir string) error {
	name := mountUnit(dir)
	_ = h.run("systemctl", "disable", "--now", name)

	return h.remove("/etc/systemd/system/" + name)
}
