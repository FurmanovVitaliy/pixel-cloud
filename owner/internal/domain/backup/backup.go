// Package backup builds restic backup commands, parses snapshots, and renders systemd timer units.
//
// Boundaries: pure command construction, snapshot parsing/staleness, and unit rendering; execution lives in adapters.
// Invariants: staleAfter is 24 hours; snapshots are sorted newest first.
// Errors: ParseSnapshots rejects malformed JSON output from restic.
// Concurrency: stateless and safe for concurrent use.
package backup

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const staleAfter = 24 * time.Hour

const backupCommand = "/usr/local/sbin/pixel-cloud-backup"

var publicKeyLine = regexp.MustCompile(`^ssh-ed25519 [A-Za-z0-9+/]+=*( [A-Za-z0-9._@-]+)?$`)

// Snapshot is one restic snapshot of the VPS.
type Snapshot struct {
	ID   string    `json:"short_id"`
	Time time.Time `json:"time"`
}

// Commands returns the restic backup and forget/prune argument lists.
func Commands(keepDaily, keepWeekly, keepMonthly int, ssh []string) [][]string {
	backup := append([]string{"restic", "backup", "--stdin-from-command", "--stdin-filename", "pixel-cloud.tar", "--tag", "vps", "--", "ssh"}, ssh...)
	forget := []string{
		"restic", "forget", "--tag", "vps",
		"--keep-daily", strconv.Itoa(keepDaily),
		"--keep-weekly", strconv.Itoa(keepWeekly),
		"--keep-monthly", strconv.Itoa(keepMonthly),
		"--prune",
	}

	return [][]string{backup, forget}
}

// ParseSnapshots parses restic's JSON snapshot list, sorted newest first.
func ParseSnapshots(data []byte) ([]Snapshot, error) {
	var snaps []Snapshot
	if err := json.Unmarshal(data, &snaps); err != nil {
		return nil, fmt.Errorf("restic's list of snapshots: %w", err)
	}

	slices.SortFunc(snaps, func(a, b Snapshot) int { return b.Time.Compare(a.Time) })

	return snaps, nil
}

// Stale reports whether the newest snapshot is older than 24h or missing.
func Stale(snaps []Snapshot, now time.Time) bool {
	return len(snaps) == 0 || now.Sub(snaps[0].Time) > staleAfter
}

// AuthorizedKeyLine validates an ed25519 public key and wraps it with a restricted forced command.
func AuthorizedKeyLine(publicKey []byte, keyPath string) (string, error) {
	line := strings.TrimSpace(string(publicKey))
	if !publicKeyLine.MatchString(line) {
		return "", fmt.Errorf("%s.pub is not an ed25519 public key", keyPath)
	}

	return `restrict,command="` + backupCommand + `" ` + line, nil
}

// TimerUnits returns the systemd user service and timer unit files for daily backups.
func TimerUnits(exe, dir string) (service, timer string) {
	service = "[Unit]\nDescription=PixelCloud: back the VPS up into restic\n\n" +
		"[Service]\nType=oneshot\nExecStart=" + exe + " backup -dir " + dir + "\n"
	timer = "[Unit]\nDescription=PixelCloud: back the VPS up once a day\n\n" +
		"[Timer]\nOnCalendar=daily\nPersistent=true\nRandomizedDelaySec=1h\n\n" +
		"[Install]\nWantedBy=timers.target\n"

	return service, timer
}
