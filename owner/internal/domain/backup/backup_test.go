package backup

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommands(t *testing.T) {
	t.Parallel()

	sshArgs := []string{"-o", "BatchMode=yes", "--", "root@192.0.2.1", "pixel-cloud-backup"}
	got := Commands(14, 8, 12, sshArgs)
	assert.Equal(t, [][]string{
		{
			"restic", "backup", "--stdin-from-command", "--stdin-filename", "pixel-cloud.tar", "--tag", "vps", "--",
			"ssh", "-o", "BatchMode=yes", "--", "root@192.0.2.1", "pixel-cloud-backup",
		},
		{"restic", "forget", "--tag", "vps", "--keep-daily", "14", "--keep-weekly", "8", "--keep-monthly", "12", "--prune"},
	}, got)
}

func TestParseSnapshots(t *testing.T) {
	t.Parallel()

	snaps, err := ParseSnapshots([]byte(`[{"time":"2026-11-12T03:00:00.5+00:00","short_id":"aaaa1111"},{"time":"2026-11-13T03:00:00Z","short_id":"bbbb2222"}]`))
	require.NoError(t, err)
	require.Len(t, snaps, 2)
	assert.Equal(t, "bbbb2222", snaps[0].ID)

	_, err = ParseSnapshots([]byte("not json"))
	require.Error(t, err)
}

func TestStale(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	assert.True(t, Stale(nil, now))
	assert.False(t, Stale([]Snapshot{{Time: now.Add(-23 * time.Hour)}}, now))
	assert.True(t, Stale([]Snapshot{{Time: now.Add(-25 * time.Hour)}}, now))
}

func TestAuthorizedKeyLine(t *testing.T) {
	t.Parallel()

	line, err := AuthorizedKeyLine([]byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample pixel-cloud-backup\n"), "/k/backup_ed25519")
	require.NoError(t, err)
	assert.Equal(t, `restrict,command="/usr/local/sbin/pixel-cloud-backup" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample pixel-cloud-backup`, line)

	_, err = AuthorizedKeyLine([]byte("ssh-rsa AAAAB3"), "/k/backup_ed25519")
	require.Error(t, err)
}

func TestTimerUnits(t *testing.T) {
	t.Parallel()

	service, timer := TimerUnits("/usr/local/bin/pixel-cloud-owner", "/srv/alice/.config/pixel-cloud-owner")
	assert.Contains(t, service, "ExecStart=/usr/local/bin/pixel-cloud-owner backup -dir /srv/alice/.config/pixel-cloud-owner\n")
	assert.Contains(t, timer, "OnCalendar=daily\n")
}
