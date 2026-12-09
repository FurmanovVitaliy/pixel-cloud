// Package cli is pixel-cloud-owner's commands: the owner's directory from the terminal, and the
// VPS's peer commands. The panel does the same through package owner.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/systemd"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/vps"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/wireguard"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/transport/panel"
	"golang.org/x/term"
)

// CommandNames returns the sorted-for-help comma-separated list of subcommand names.
func CommandNames() string {
	return "owner-init, revoke, sign, service-certs, peer-add, peer-remove, unlock, backup, backup-timer, install-service, open"
}

// Dispatch runs the named subcommand if it exists.
func Dispatch(name string, out io.Writer, args []string) (found bool, err error) {
	switch name {
	case "owner-init":
		return true, OwnerInit(out, args)
	case "revoke":
		return true, Revoke(out, args)
	case "sign":
		return true, Sign(out, args)
	case "service-certs":
		return true, ServiceCerts(out, args)
	case "peer-add":
		return true, PeerAdd(out, args)
	case "peer-remove":
		return true, PeerRemove(out, args)
	case "unlock":
		return true, Unlock(out, args)
	case "backup":
		return true, Backup(out, args)
	case "backup-timer":
		return true, BackupTimer(out, args)
	case "install-service":
		return true, InstallService(out, args)
	case "open":
		return true, Open(out, args)
	default:
		return false, nil
	}
}

// OwnerInit creates the owner's directory with its settings and keys.
func OwnerInit(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("owner-init", flag.ContinueOnError)
	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory")
	endpoint := fs.String("endpoint", "", "the VPS's public WireGuard address, host:port")
	serverKey := fs.String("server-key", "", "the VPS's WireGuard public key")
	network := fs.String("network", "10.0.0.1/24", "the VPS's address in the tunnel with the tunnel's prefix")
	hubPort := fs.Int("hub-port", 44046, "the hub's port for stations in the tunnel")

	image := fs.String("image", "", "the session image, pinned by digest: name@sha256:...")
	if err := fs.Parse(args); err != nil {
		return err
	}

	res, err := ownerdir.Init(*dir, registry.InitParams{
		Endpoint: *endpoint, ServerKey: *serverKey, Network: *network, HubPort: *hubPort, Image: *image,
	})
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "your PC's address in the tunnel: %s (deploy/vps/README.md: the owner's peer)\n", res.OwnerAddress)
	_, _ = fmt.Fprintf(out, "owner directory: %s (back it up: without it no station can be issued and the players' data cannot be read)\n", *dir)
	_, _ = fmt.Fprintln(out, "build the station binary with:")
	_, _ = fmt.Fprintf(out, "  go build -ldflags \"-X github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/install.ownerKey=%s\" ./station-node/cmd\n", res.OwnerPublicKey)
	_, _ = fmt.Fprintln(out, servicesCertsHint)

	return nil
}

// servicesCertsHint says where the services' certificates go on the VPS.
const servicesCertsHint = "copy ca.pem and auth.*, hub.*, gateway.* (.pem and .key) to /srv/pixel-cloud/tls on the VPS: " +
	"each service's certificate (tls.cert, tls.key; the gateway's also clients.cert, clients.key) and the CA they check each other by (tls.ca, clients.ca)"

// ServiceCerts issues the services' certificates again: for a VPS set up before each service had
// its own, or when they expire.
func ServiceCerts(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("service-certs", flag.ContinueOnError)

	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	names, err := ownerdir.Open(*dir).ServiceCerts()
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "issued %s in %s\n", strings.Join(names, ", "), *dir)
	_, _ = fmt.Fprintln(out, servicesCertsHint)

	return nil
}

// Revoke marks a station revoked in the register; the VPS removes its peer.
func Revoke(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("revoke", flag.ContinueOnError)
	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory")

	name := fs.String("name", "", "the station's name")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := ownerdir.Open(*dir).Revoke(*name); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "revoked %s in the register\n", *name)
	_, _ = fmt.Fprintln(out, "remove its peer on the VPS (see docs/deploy/vps.md); a station that came from an account page is banned in the panel")

	return nil
}

// Sign signs a file with the owner's key.
func Sign(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)

	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if fs.NArg() != 1 {
		return errors.New("usage: sign [-dir dir] file")
	}

	if err := ownerdir.Open(*dir).Sign(fs.Arg(0)); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "signed %s\n", fs.Arg(0))

	return nil
}

// run runs a command on this machine, its output going to the user.
func run(out io.Writer) vps.Runner {
	return func(name string, args ...string) error {
		cmd := exec.CommandContext(context.Background(), name, args...) //nolint:gosec // internal command and args, not user-controlled

		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
		}

		return nil
	}
}

// PeerAdd lets a station into the tunnel: on the VPS over SSH, or with -wg-config on the
// machine holding that configuration.
func PeerAdd(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("peer-add", flag.ContinueOnError)
	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory, whose settings name the VPS")

	wgConfig := fs.String("wg-config", "", "change this wg-quick configuration here instead of the VPS's")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if fs.NArg() != 1 {
		return errors.New("usage: peer-add [-dir dir | -wg-config file] station.peer")
	}

	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}

	var peer wireguard.Peer
	if *wgConfig != "" {
		peer, err = vps.PeerAdd(*wgConfig, data, run(out))
	} else {
		var sh *ssh.SSH
		if sh, err = ownerdir.Open(*dir).VPS(); err != nil {
			return err
		}

		peer, err = vps.RemotePeerAdd(context.Background(), sh, data)
	}

	if errors.Is(err, vps.ErrNotLive) {
		_, _ = fmt.Fprintf(out, "warning: %v\n", err)
	} else if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "added %s at %s\n", peer.Name, peer.Address)

	return nil
}

// PeerRemove removes a station's peer: on the VPS over SSH, or with -wg-config here.
func PeerRemove(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("peer-remove", flag.ContinueOnError)
	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory, whose settings name the VPS")
	name := fs.String("name", "", "the station's name")

	wgConfig := fs.String("wg-config", "", "change this wg-quick configuration here instead of the VPS's")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var err error
	if *wgConfig != "" {
		err = vps.PeerRemove(*wgConfig, *name, run(out))
	} else {
		var sh *ssh.SSH
		if sh, err = ownerdir.Open(*dir).VPS(); err != nil {
			return err
		}

		err = vps.RemotePeerRemove(context.Background(), sh, *name)
	}

	if errors.Is(err, vps.ErrNotLive) {
		_, _ = fmt.Fprintf(out, "warning: %v\n", err)
	} else if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "removed %s\n", *name)

	return nil
}

// Unlock opens the VPS's volume after a boot, asking for the passphrase here.
func Unlock(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("unlock", flag.ContinueOnError)

	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory, whose settings name the VPS")
	if err := fs.Parse(args); err != nil {
		return err
	}

	sh, err := ownerdir.Open(*dir).VPS()
	if err != nil {
		return err
	}

	_, _ = fmt.Fprint(out, "LUKS passphrase: ")

	passphrase, err := term.ReadPassword(int(os.Stdin.Fd()))

	_, _ = fmt.Fprintln(out)

	if err != nil {
		return err
	}

	defer clear(passphrase)

	return vps.Unlock(context.Background(), sh, passphrase, out)
}

// Backup pulls the VPS's backup into restic; the daily timer runs it.
func Backup(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)

	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	return ownerdir.Open(*dir).Backup(context.Background(), out)
}

// BackupTimer runs Backup once a day from a systemd timer of this user.
func BackupTimer(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("backup-timer", flag.ContinueOnError)

	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}

	abs, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}

	if err := ownerdir.Open(abs).InstallTimer(exe); err != nil {
		return err
	}

	_, _ = fmt.Fprintln(out, "the backup runs once a day: systemctl --user list-timers pixel-cloud-backup.timer")

	return nil
}

// InstallService runs the panel as the user's service, from boot when lingering is on.
func InstallService(out io.Writer, args []string) error {
	fs := flag.NewFlagSet("install-service", flag.ContinueOnError)

	dir := fs.String("dir", ownerdir.DefaultDir(), "the owner's directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}

	abs, err := filepath.Abs(*dir)
	if err != nil {
		return err
	}

	if err := ownerdir.Open(abs).InstallService(exe); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(out, "the panel runs at http://%s: open it with \"PixelCloud Owner\" in the menu, or pixel-cloud-owner open\n", systemd.ServiceAddress)
	_, _ = fmt.Fprintf(out, "to start it at boot, before you log in: loginctl enable-linger %s\n", os.Getenv("USER"))

	return nil
}

// Open opens the running panel in the browser, logged in.
func Open(out io.Writer, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: open")
	}

	sock, err := systemd.OpenerSocket()
	if err != nil {
		return err
	}

	path, err := panel.RequestLoginPath(sock)
	if err != nil {
		return err
	}

	link := "http://" + systemd.ServiceAddress + path
	if err := exec.CommandContext(context.Background(), "xdg-open", link).Run(); err != nil { //nolint:gosec // internal command and args, not user-controlled
		_, _ = fmt.Fprintf(out, "open the link yourself (%v): %s\n", err, link)
	}

	return nil
}
