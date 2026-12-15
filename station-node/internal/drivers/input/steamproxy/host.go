package steamproxy

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Paths the station and udev share. The publish script is installed here and a self-update
// rewrites it: the running service cannot.
const (
	RuntimeDir = "/run/pixel-cloud-station"
	// InputRoot is on devtmpfs. /run is a nodev tmpfs: the kernel refuses to open a device
	// node there, so the game would see the node and still get EACCES.
	InputRoot    = "/dev/pixel-cloud-steam"
	TmpfilesPath = "/etc/tmpfiles.d/pixel-cloud-steam-input.conf"
	UdevPath     = "/etc/udev/rules.d/70-pixel-cloud-uinput.rules"
	PublishPath  = "/opt/pixel-cloud-station/input-publish"
	// Seat is not seat0, so the owner's desktop does not take the session's devices.
	Seat = "seat-pixelcloud"
	// NodePrefix is the CUSE device name, /dev/pcuinput-<session>.
	NodePrefix = "pcuinput-"
)

// UdevRule is the station's input rule: the station's uinput and cuse, the proxy node for the
// game user, and the seat plus the publish of event nodes whose phys the proxy set.
// phys is an attribute of the parent input device. The event node has no phys file, so ATTR
// never matches: the device stays on seat0 and the session directory never receives the node.
func UdevRule(serviceUser, gameUser string) string {
	return fmt.Sprintf(`KERNEL=="uinput", SUBSYSTEM=="misc", GROUP=%q, MODE="0660", OPTIONS+="static_node=uinput"
KERNEL=="cuse", SUBSYSTEM=="misc", GROUP=%q, MODE="0660", OPTIONS+="static_node=cuse"
KERNEL=="%s*", SUBSYSTEM=="cuse", GROUP=%q, MODE="0660"
ACTION=="add", SUBSYSTEM=="input", KERNEL=="event*", ATTRS{phys}=="pixelcloud/*", ENV{ID_SEAT}=%q, RUN+="%s %%k"
`, serviceUser, serviceUser, NodePrefix, gameUser, Seat, PublishPath)
}

// PublishScript creates one event node in the session directory named by the device's phys.
// udev runs it as root. The directory is not writable by the game, so the node cannot be swapped
// for a link before it is owned by the game user.
func PublishScript(gameUser string) string {
	return fmt.Sprintf(`#!/bin/sh
# udev, as root, publishes one event node into the session directory.
set -eu
event=${1:-}
case "$event" in
  event[0-9]|event[0-9][0-9]|event[0-9][0-9][0-9]|event[0-9][0-9][0-9][0-9]|event[0-9][0-9][0-9][0-9][0-9]) ;;
  *) exit 0 ;;
esac
sys=/sys/class/input/$event/device/phys
[ -r "$sys" ] || exit 0
phys=$(cat "$sys")
case "$phys" in
  pixelcloud/[A-Za-z0-9_-]*) ;;
  *) exit 0 ;;
esac
session=${phys#pixelcloud/}
[ "${#session}" -le 64 ] || exit 0
case "$session" in
  *[!A-Za-z0-9_-]*) exit 0 ;;
esac
dir=%s/$session
case "$dir" in
  %s/*) ;;
  *) exit 0 ;;
esac
[ -d "$dir" ] && [ ! -L "$dir" ] || exit 0
src=/dev/input/$event
[ -c "$src" ] || exit 0
maj=$(stat -c '%%t' "$src")
min=$(stat -c '%%T' "$src")
maj=$((16#$maj))
min=$((16#$min))
node=$dir/$event
rm -f -- "$node"
mknod -m 0600 "$node" c "$maj" "$min"
chown --no-dereference -- %s:%s "$node"
chmod 0660 "$node"
`, InputRoot, InputRoot, gameUser, gameUser)
}

// Tmpfiles recreates InputRoot at boot. devtmpfs comes up empty, and the station user
// cannot create a directory in /dev.
func Tmpfiles(serviceUser, gameUser string) string {
	return fmt.Sprintf("d %s 0750 %s %s - -\n", InputRoot, serviceUser, gameUser)
}

// HostReady reports whether this PC can give a session its own uinput. A missing rule, a
// nodev directory, or a cuse the station cannot open keeps Steam Input off.
func HostReady() error {
	rule, err := os.ReadFile(UdevPath)
	if err != nil || !bytes.Contains(rule, []byte(Seat)) || !bytes.Contains(rule, []byte(PublishPath)) ||
		!bytes.Contains(rule, []byte(NodePrefix+"*")) || !bytes.Contains(rule, []byte(`ATTRS{phys}`)) {
		return errors.New("udev seat rule is missing")
	}

	if dirErr := DirReady(); dirErr != nil {
		return dirErr
	}

	f, err := os.OpenFile("/dev/cuse", os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("cuse device is not openable: %w", err)
	}

	return f.Close()
}

// DirReady reports whether published event nodes can be opened. The directory is created
// by installation; the service does not invent it.
func DirReady() error {
	info, err := os.Lstat(InputRoot)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("steam input directory is missing")
	}

	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil || mountNodev(string(data), InputRoot) {
		return errors.New("steam input directory is on a nodev mount")
	}

	return nil
}

// mountNodev reports whether path sits on a nodev mount. No matching mount fails closed.
func mountNodev(mountinfo, path string) bool {
	best := ""
	nodev := true

	for line := range strings.SplitSeq(mountinfo, "\n") {
		point, opts, ok := mountFields(line)
		if !ok || !mountCovers(point, path) || len(point) < len(best) {
			continue
		}

		best = point
		nodev = optionSet(opts, "nodev")
	}

	return best == "" || nodev
}

func mountCovers(point, path string) bool {
	return point == path || strings.HasPrefix(path, point+"/")
}

func mountFields(line string) (point, opts string, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 10 {
		return "", "", false
	}

	sep := -1

	for i := 6; i < len(fields); i++ {
		if fields[i] == "-" {
			sep = i
			break
		}
	}

	if sep < 0 || sep+3 >= len(fields) {
		return "", "", false
	}

	return fields[4], fields[5] + "," + fields[sep+3], true
}

func optionSet(opts, name string) bool {
	for opt := range strings.SplitSeq(opts, ",") {
		if opt == name {
			return true
		}
	}

	return false
}

// ValidID is the session id charset the container name and the phys path both allow.
func ValidID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}

	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}

	return true
}
