package ownerdir

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/backup"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
)

func backupSSH(s registry.Settings) ([]string, error) {
	var extra []string
	if s.BackupKey != "" {
		extra = []string{"-i", s.BackupKey, "-o", "IdentitiesOnly=yes"}
	}

	return ssh.New(s.VPS, extra...).Unshared().Args("pixel-cloud-backup")
}

func (d *Dir) resticEnv() (registry.Settings, []string, error) {
	s, err := d.Settings()
	if err != nil {
		return s, nil, err
	}

	if s.Restic == "" {
		return s, nil, errors.New("no restic repository in the settings")
	}

	if !d.HasResticPassword() {
		return s, nil, errors.New("no restic password in the settings")
	}

	return s, []string{"RESTIC_REPOSITORY=" + s.Restic, "RESTIC_PASSWORD_FILE=" + d.ResticPasswordFile()}, nil
}

// Backup pulls the VPS's backup into restic and prunes old snapshots.
func (d *Dir) Backup(ctx context.Context, out io.Writer) error {
	s, err := d.Settings()
	if err != nil {
		return err
	}

	if s.VPS == "" {
		return ErrNoVPS
	}

	s, env, err := d.resticEnv()
	if err != nil {
		return err
	}

	sshArgs, err := backupSSH(s)
	if err != nil { //coverage:ignore // PrivateDir failure already covered in ssh package
		return err
	}

	for _, command := range backup.Commands(s.KeepDaily, s.KeepWeekly, s.KeepMonthly, sshArgs) {
		if err := d.run(ctx, command[0], command[1:], env, out); err != nil {
			return err
		}
	}

	return nil
}

// InitRestic initializes the restic repository configured in settings.
func (d *Dir) InitRestic(ctx context.Context, out io.Writer) error {
	_, env, err := d.resticEnv()
	if err != nil {
		return err
	}

	return d.run(ctx, "restic", []string{"init"}, env, out)
}

// Snapshots lists VPS snapshots in restic, newest first.
func (d *Dir) Snapshots(ctx context.Context) ([]backup.Snapshot, error) {
	_, env, err := d.resticEnv()
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer
	// --no-lock: a read of the list does not wait on a backup that holds the repository lock.
	if err := d.run(ctx, "restic", []string{"snapshots", "--no-lock", "--tag", "vps", "--json"}, env, &out); err != nil {
		return nil, fmt.Errorf("%w: %s", err, bytes.TrimSpace(out.Bytes()))
	}

	return backup.ParseSnapshots(out.Bytes())
}

// MakeBackupKey creates the backup SSH key if absent, records it in settings, and returns
// its restricted authorized_keys line.
func (d *Dir) MakeBackupKey() (string, error) {
	key := d.file(backupKeyFile)
	if _, err := os.Stat(key); errors.Is(err, os.ErrNotExist) {
		args := []string{"-q", "-t", "ed25519", "-N", "", "-C", "pixel-cloud-backup", "-f", key}
		if err := d.run(context.Background(), "ssh-keygen", args, nil, io.Discard); err != nil {
			return "", err
		}
	}

	public, err := os.ReadFile(key + ".pub") //nolint:gosec // owner/peer config path, not external input
	if err != nil {
		return "", err
	}

	line, err := backup.AuthorizedKeyLine(public, key)
	if err != nil {
		return "", err
	}

	s, err := d.Settings()
	if err != nil {
		return "", err
	}

	if s.BackupKey != key {
		s.BackupKey = key
		if err := d.SaveSettings(s); err != nil { //coverage:ignore // SaveSettings on valid settings in writable dir
			return "", err
		}
	}

	return line, nil
}
