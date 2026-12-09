// Package vps runs owner operations against the VPS over SSH (and local wg-quick files).
//
// Boundaries: executes shell commands via adapters/ssh and delegates parsing/validation to domain packages.
// Invariants: commands are built from constants and validated domain inputs, never raw browser text.
// Errors: ErrNotLive when wg0.conf updated on disk but wg set failed; configedit.ErrConfigChanged on race.
// Concurrency: stateless and safe for concurrent use.
package vps

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/configedit"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/logs"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/overview"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/wireguard"
)

const (
	readWireGuard    = "cat " + wireguard.DefaultConfig
	volumeStateCmd   = "mountpoint -q /srv/pixel-cloud && echo unlocked || echo locked"
	unlockVolumeCmd  = "pixel-cloud-unlock --stdin"
	hasAuthorizedKey = "grep -qxF -f /dev/stdin /root/.ssh/authorized_keys && echo present || echo absent"
	addAuthorizedKey = "umask 077 && cat >> /root/.ssh/authorized_keys"
)

// Runner runs a command on the machine holding wg0.conf.
type Runner func(name string, args ...string) error

// ErrNotLive tells a peer change is in the configuration but not in the running interface.
var ErrNotLive = errors.New("the running interface did not take the change")

// WriteConfigCommand returns the shell script that verifies old SHA-256, writes new content,
// verifies new SHA-256, and atomically replaces path.
func WriteConfigCommand(path, was, next string) string {
	return "umask 077; f='" + path + "'\n" +
		"printf '%s  %s\\n' " + was + " \"$f\" | sha256sum -c >/dev/null 2>&1 || { echo \"$f changed on the VPS since it was read: try again\" >&2; exit 3; }\n" +
		"cat > \"$f.new\" || exit 4\n" +
		"printf '%s  %s\\n' " + next + " \"$f.new\" | sha256sum -c >/dev/null 2>&1 || { rm -f \"$f.new\"; echo \"$f did not arrive whole: nothing changed\" >&2; exit 4; }\n" +
		"mv -f \"$f.new\" \"$f\""
}

// PeerAdd adds a station peer to a local wg-quick configuration file and applies it live.
func PeerAdd(wgConfig string, data []byte, run Runner) (wireguard.Peer, error) {
	peer, addr, err := wireguard.ReadPeer(data)
	if err != nil {
		return peer, err
	}

	server, err := readServerConfig(wgConfig)
	if err != nil {
		return peer, err
	}

	text, err := wireguard.AddPeer(server, peer, addr)
	if err != nil {
		return peer, err
	}

	if err := os.WriteFile(server.Path, []byte(text), 0o600); err != nil {
		return peer, err
	}

	if err := run("wg", "set", server.Iface(), "peer", peer.WireGuard, "allowed-ips", addr.String()+"/32"); err != nil {
		return peer, fmt.Errorf("%w: the peer is in %s: %w", ErrNotLive, server.Path, err)
	}

	return peer, nil
}

// PeerRemove removes a station peer from a local wg-quick configuration file and applies it live.
func PeerRemove(wgConfig, name string, run Runner) error {
	server, err := readServerConfig(wgConfig)
	if err != nil {
		return err
	}

	text, public, err := wireguard.RemovePeer(server, name)
	if err != nil {
		return err
	}

	if err := os.WriteFile(server.Path, []byte(text), 0o600); err != nil {
		return err
	}

	if public != "" {
		if err := run("wg", "set", server.Iface(), "peer", public, "remove"); err != nil {
			return fmt.Errorf("%w: the peer is gone from %s: %w", ErrNotLive, server.Path, err)
		}
	}

	return nil
}

// RemotePeerAdd adds a station peer on the VPS over SSH.
func RemotePeerAdd(ctx context.Context, sh ssh.Shell, data []byte) (wireguard.Peer, error) {
	peer, addr, err := wireguard.ReadPeer(data)
	if err != nil {
		return peer, err
	}

	server, err := remoteConfig(ctx, sh)
	if err != nil {
		return peer, err
	}

	text, err := wireguard.AddPeer(server, peer, addr)
	if err != nil {
		return peer, err
	}

	set := "wg set " + server.Iface() + " peer " + peer.WireGuard + " allowed-ips " + addr.String() + "/32"

	return peer, remoteWrite(ctx, sh, server, text, set)
}

// RemotePeerRemove removes a station peer on the VPS over SSH.
func RemotePeerRemove(ctx context.Context, sh ssh.Shell, name string) error {
	if !trust.StationName.MatchString(name) {
		return errors.New("the station's name: lowercase letters, digits and dashes, up to 32")
	}

	server, err := remoteConfig(ctx, sh)
	if err != nil {
		return err
	}

	text, public, err := wireguard.RemovePeer(server, name)
	if err != nil {
		return err
	}

	if public == "" {
		return remoteWrite(ctx, sh, server, text, "true")
	}

	return remoteWrite(ctx, sh, server, text, "wg set "+server.Iface()+" peer "+public+" remove")
}

// ServicesOverview reads the VPS's services and host metrics.
func ServicesOverview(ctx context.Context, sh ssh.Shell) (overview.Overview, error) {
	out, err := ssh.Output(ctx, sh, overview.Command(), overview.OutputMax)
	if err != nil {
		return overview.Overview{}, err
	}

	return overview.Parse(out, time.Now())
}

// RestartService restarts one service's container on the VPS.
func RestartService(ctx context.Context, sh ssh.Shell, service string) error {
	cmd, err := overview.RestartCommand(service)
	if err != nil {
		return err
	}

	_, err = ssh.Output(ctx, sh, cmd, 4096)

	return err
}

// ReadConfig reads and masks secrets in a service's configuration on the VPS.
func ReadConfig(ctx context.Context, sh ssh.Shell, service string) (configedit.Config, error) {
	file, text, err := readConfig(ctx, sh, service)
	if err != nil {
		return configedit.Config{}, err
	}

	return configedit.Present(service, file, text), nil
}

// WriteConfig validates and writes an edited configuration to the VPS.
func WriteConfig(ctx context.Context, sh ssh.Shell, service, sum, edited string) (configedit.Written, error) {
	file, text, err := readConfig(ctx, sh, service)
	if err != nil {
		return configedit.Written{}, err
	}

	next, written, err := configedit.PrepareEdit(service, file, text, sum, edited)
	if err != nil || !written.Changed {
		return written, err
	}

	cmd := configedit.WriteInPlaceCommand(file.Path, sum, configedit.SHA256Hex(next))
	if _, err = ssh.Exchange(ctx, sh, cmd, strings.NewReader(next), 4096); err != nil {
		return configedit.Written{}, err
	}

	return written, nil
}

// Logs reads the latest lines of a service's journalctl log on the VPS.
func Logs(ctx context.Context, sh ssh.Shell, q logs.Query) ([]logs.Line, error) {
	command, err := logs.Command(q)
	if err != nil {
		return nil, err
	}

	out, err := ssh.Output(ctx, sh, command, logs.OutputMax)
	if err != nil {
		return nil, err
	}

	return logs.Parse(out)
}

// VolumeState reports whether /srv/pixel-cloud on the VPS is still locked.
func VolumeState(ctx context.Context, sh ssh.Shell) (locked bool, err error) {
	answer, err := ssh.Output(ctx, sh, volumeStateCmd, 64)
	if err != nil {
		return false, err
	}

	switch answer {
	case "locked\n":
		return true, nil
	case "unlocked\n":
		return false, nil
	}

	return false, fmt.Errorf("the VPS answered %q about its volume", answer)
}

// Unlock opens the VPS's encrypted volume with passphrase and starts PixelCloud.
func Unlock(ctx context.Context, sh ssh.Shell, passphrase []byte, out io.Writer) error {
	if len(passphrase) == 0 {
		return errors.New("the passphrase is empty")
	}

	return sh.Run(ctx, unlockVolumeCmd, bytes.NewReader(passphrase), out, out)
}

// InstallBackupKey adds the restricted backup public key line to /root/.ssh/authorized_keys once.
func InstallBackupKey(ctx context.Context, sh ssh.Shell, line string) error {
	if strings.ContainsAny(line, "\r\n") {
		return errors.New("an authorized_keys line is one line")
	}

	answer, err := ssh.Exchange(ctx, sh, hasAuthorizedKey, strings.NewReader(line+"\n"), 64)
	if err != nil {
		return err
	}

	switch answer {
	case "present\n":
		return nil
	case "absent\n":
	default:
		return fmt.Errorf("the VPS answered %q about its authorized_keys", answer)
	}

	_, err = ssh.Exchange(ctx, sh, addAuthorizedKey, strings.NewReader(line+"\n"), 4096)

	return err
}

func readServerConfig(path string) (*wireguard.ServerConfig, error) {
	data, err := os.ReadFile(path) //nolint:gosec // owner/peer config path, not external input
	if err != nil {
		return nil, err
	}

	return wireguard.ParseServerConfig(path, string(data))
}

func remoteConfig(ctx context.Context, sh ssh.Shell) (*wireguard.ServerConfig, error) {
	text, err := ssh.Output(ctx, sh, readWireGuard, wireguard.MaxConfigSize)
	if err != nil {
		return nil, err
	}

	return wireguard.ParseServerConfig(wireguard.DefaultConfig, text)
}

func remoteWrite(ctx context.Context, sh ssh.Shell, c *wireguard.ServerConfig, text, set string) error {
	write := WriteConfigCommand(c.Path, configedit.SHA256Hex(c.Text), configedit.SHA256Hex(text))
	if _, err := ssh.Exchange(ctx, sh, write, strings.NewReader(text), 4096); err != nil {
		return fmt.Errorf("writing %s on the VPS: %w", c.Path, err)
	}

	if _, err := ssh.Output(ctx, sh, set, 4096); err != nil {
		return fmt.Errorf("%w: %s on the VPS is changed: %w", ErrNotLive, c.Path, err)
	}

	return nil
}

func readConfig(ctx context.Context, sh ssh.Shell, service string) (configedit.ConfigFile, string, error) {
	file, ok := configedit.File(service)
	if !ok {
		return file, "", fmt.Errorf("%s has no configuration the panel edits", service)
	}

	text, err := ssh.Output(ctx, sh, "cat '"+file.Path+"'", configedit.MaxSize)

	return file, text, err
}
