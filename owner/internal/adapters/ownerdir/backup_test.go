package ownerdir

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/backup"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBackupCommands(t *testing.T) {
	t.Parallel()

	sshArgs := []string{"-o", "BatchMode=yes", "--", "root@192.0.2.1", "pixel-cloud-backup"}
	got := backup.Commands(14, 8, 12, sshArgs)
	assert.Equal(t, [][]string{
		{
			"restic", "backup", "--stdin-from-command", "--stdin-filename", "pixel-cloud.tar", "--tag", "vps", "--",
			"ssh", "-o", "BatchMode=yes", "--", "root@192.0.2.1", "pixel-cloud-backup",
		},
		{"restic", "forget", "--tag", "vps", "--keep-daily", "14", "--keep-weekly", "8", "--keep-monthly", "12", "--prune"},
	}, got)
}

// commands records what the owner's PC would run and answers from a script.
type commands struct {
	ran    [][]string
	env    [][]string
	answer map[string]string
	fail   map[string]error
}

func (c *commands) run(_ context.Context, name string, args, env []string, out io.Writer) error {
	line := append([]string{name}, args...)
	c.ran = append(c.ran, line)
	c.env = append(c.env, env)

	key := strings.Join(line, " ")
	if err, ok := c.fail[key]; ok {
		return err
	}

	if out != nil {
		io.WriteString(out, c.answer[key])
	}

	return nil
}

func backupDir(t *testing.T) *Dir {
	t.Helper()
	d := newDir(t)
	require.NoError(t, d.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", Restic: "/b", KeepDaily: 14, KeepWeekly: 8, KeepMonthly: 12}))
	require.NoError(t, d.SetResticPassword("pw"))

	return d
}

func TestBackup_RunsResticWithThePasswordFile(t *testing.T) {
	t.Parallel()

	d := backupDir(t)
	c := &commands{}
	d.run = c.run
	require.NoError(t, d.Backup(context.Background(), io.Discard))
	require.Len(t, c.ran, 2)
	assert.Equal(t, []string{"restic", "backup"}, c.ran[0][:2])
	assert.Equal(t, "pixel-cloud-backup", c.ran[0][len(c.ran[0])-1])
	assert.Contains(t, c.env[0], "RESTIC_REPOSITORY=/b")
	assert.Contains(t, c.env[0], "RESTIC_PASSWORD_FILE="+d.ResticPasswordFile())

	// A failed backup is not followed by forget: the old snapshots stay.
	c = &commands{fail: map[string]error{}}
	d.run = c.run
	c.fail[strings.Join(BackupCommandsFor(t, d)[0], " ")] = errors.New("exit status 1")
	require.Error(t, d.Backup(context.Background(), io.Discard))
	assert.Len(t, c.ran, 1)
}

// BackupCommandsFor is the commands Backup runs for d.
func BackupCommandsFor(t *testing.T, d *Dir) [][]string {
	t.Helper()

	s, err := d.Settings()
	require.NoError(t, err)
	sshArgs, err := backupSSH(s)
	require.NoError(t, err)

	return backup.Commands(s.KeepDaily, s.KeepWeekly, s.KeepMonthly, sshArgs)
}

func TestBackup_NeedsItsSettings(t *testing.T) {
	t.Parallel()

	d := newDir(t)
	d.run = (&commands{}).run
	require.ErrorContains(t, d.Backup(context.Background(), io.Discard), "VPS")
	require.NoError(t, d.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", KeepDaily: 1}))
	require.ErrorContains(t, d.Backup(context.Background(), io.Discard), "restic repository")
	require.NoError(t, d.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", Restic: "/b", KeepDaily: 1}))
	assert.ErrorContains(t, d.Backup(context.Background(), io.Discard), "password")
}

func TestSnapshots_Parse(t *testing.T) {
	t.Parallel()

	d := backupDir(t)
	d.run = (&commands{answer: map[string]string{
		"restic snapshots --no-lock --tag vps --json": `[{"time":"2026-11-12T03:00:00.5+00:00","short_id":"aaaa1111","id":"aaaa1111ffff"},
			{"time":"2026-11-13T03:00:00Z","short_id":"bbbb2222","id":"bbbb2222ffff"}]`,
	}}).run

	snaps, err := d.Snapshots(context.Background())
	require.NoError(t, err)
	require.Len(t, snaps, 2)
	assert.Equal(t, "bbbb2222", snaps[0].ID, "newest first")
	assert.Equal(t, time.Date(2026, 11, 13, 3, 0, 0, 0, time.UTC), snaps[0].Time.UTC())

	d.run = (&commands{answer: map[string]string{"restic snapshots --no-lock --tag vps --json": "not json"}}).run

	_, err = d.Snapshots(context.Background())
	assert.Error(t, err)
}

func TestStale(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	assert.True(t, backup.Stale(nil, now))
	assert.False(t, backup.Stale([]backup.Snapshot{{Time: now.Add(-23 * time.Hour)}}, now))
	assert.True(t, backup.Stale([]backup.Snapshot{{Time: now.Add(-25 * time.Hour)}}, now))
}

func TestTimerUnits(t *testing.T) {
	t.Parallel()

	service, timer := backup.TimerUnits("/usr/local/bin/pixel-cloud-owner", "/srv/alice/.config/pixel-cloud-owner")
	assert.Contains(t, service, "ExecStart=/usr/local/bin/pixel-cloud-owner backup -dir /srv/alice/.config/pixel-cloud-owner\n")
	assert.Contains(t, service, "Type=oneshot\n")

	for _, line := range []string{"OnCalendar=daily\n", "Persistent=true\n", "RandomizedDelaySec=1h\n", "WantedBy=timers.target\n"} {
		assert.Contains(t, timer, line)
	}
}

func TestInstallTimer(t *testing.T) {
	d := newDir(t)
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)

	c := &commands{}
	d.run = c.run
	require.NoError(t, d.InstallTimer("/usr/local/bin/pixel-cloud-owner"))

	for _, unit := range []string{"pixel-cloud-backup.service", "pixel-cloud-backup.timer"} {
		assert.FileExists(t, filepath.Join(config, "systemd", "user", unit))
	}

	assert.Equal(t, [][]string{
		{"systemctl", "--user", "daemon-reload"},
		{"systemctl", "--user", "enable", "--now", "pixel-cloud-backup.timer"},
	}, c.ran)
	assert.Error(t, d.InstallTimer("pixel-cloud-owner"), "a relative path does not run from systemd")
}

func TestMakeBackupKey(t *testing.T) {
	t.Parallel()

	d := newDir(t)
	require.NoError(t, d.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", KeepDaily: 1}))
	key := filepath.Join(d.Path(), "backup_ed25519")

	d.run = func(_ context.Context, name string, _, _ []string, _ io.Writer) error {
		require.Equal(t, "ssh-keygen", name)
		require.NoError(t, os.WriteFile(key+".pub", []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample pixel-cloud-backup\n"), 0o644))

		return os.WriteFile(key, []byte("private"), 0o600)
	}
	line, err := d.MakeBackupKey()
	require.NoError(t, err)
	assert.Equal(t, `restrict,command="/usr/local/sbin/pixel-cloud-backup" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample pixel-cloud-backup`, line)

	s, err := d.Settings()
	require.NoError(t, err)
	assert.Equal(t, key, s.BackupKey)

	// A second time the key is kept, not made again.
	d.run = func(context.Context, string, []string, []string, io.Writer) error {
		t.Fatal("ssh-keygen ran again")
		return nil
	}
	again, err := d.MakeBackupKey()
	require.NoError(t, err)
	assert.Equal(t, line, again)
}
