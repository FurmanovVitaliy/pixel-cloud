// Package systemd installs and queries systemd user units and desktop entries for pixel-cloud-owner.
//
// Boundaries: local user unit files and systemctl calls; command execution is injected via RunFunc.
// Invariants: opener socket is placed only in XDG_RUNTIME_DIR; paths are validated against unit specifiers.
// Errors: returns errors on missing XDG_RUNTIME_DIR, unsafe paths, or systemctl failures.
// Concurrency: stateless and safe for concurrent use.
package systemd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/backup"
)

const userUnits = "--user"

// ServiceAddress is where the panel listens when it runs as a service.
const ServiceAddress = "127.0.0.1:8740"

// RunFunc runs a local command with optional extra environment variables.
type RunFunc func(ctx context.Context, name string, args, env []string, out io.Writer) error

// ExecRun is the default RunFunc backed by os/exec.
func ExecRun(ctx context.Context, name string, args, env []string, out io.Writer) error {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // internal command and args, not user-controlled

	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = out, out

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}

	return nil
}

// OpenerSocket returns the unix socket path in XDG_RUNTIME_DIR for requesting login links.
func OpenerSocket() (string, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return "", errors.New("no XDG_RUNTIME_DIR: the opener's socket lives only in the user's runtime directory")
	}

	return filepath.Join(dir, "pixel-cloud-owner.sock"), nil
}

// ServiceUnits returns the panel's systemd user unit and desktop entry contents.
func ServiceUnits(exe, dir, path string) (service, desktop string) {
	service = "[Unit]\nDescription=PixelCloud: the owner's panel\n\n" +
		"[Service]\nExecStart=" + exe + " -dir " + dir + " -no-open -listen " + ServiceAddress + "\n" +
		unitEnvironment("PATH", path) +
		"Restart=on-failure\nRestartSec=5s\n\n" +
		"[Install]\nWantedBy=default.target\n"
	desktop = "[Desktop Entry]\nType=Application\nName=PixelCloud Owner\n" +
		"Comment=Open the owner's panel\nExec=" + exe + " open\nTerminal=false\nCategories=Network;\n"

	return service, desktop
}

func unitEnvironment(name, value string) string {
	if value == "" {
		return ""
	}

	value = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(name + "=" + value)

	return `Environment="` + value + "\"\n"
}

// InstallService writes the panel's user unit and desktop entry and restarts the service.
func InstallService(exe, dir string, run RunFunc) error {
	if err := checkUnitPaths(exe, dir); err != nil {
		return err
	}

	path := os.Getenv("PATH")
	if strings.ContainsAny(path, "\n") {
		return errors.New("PATH must not hold a line break")
	}

	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}

	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}

		data = filepath.Join(home, ".local", "share")
	}

	// The unit first, in this order: one that cannot be written leaves the menu entry as it was.
	service, desktop := ServiceUnits(exe, dir, path)
	for _, f := range []struct{ target, text string }{
		{filepath.Join(config, "systemd", "user", "pixel-cloud-owner.service"), service},
		{filepath.Join(data, "applications", "pixel-cloud-owner.desktop"), desktop},
	} {
		if err := os.MkdirAll(filepath.Dir(f.target), 0o755); err != nil { //nolint:gosec // owner-local directory
			return err
		}

		if err := os.WriteFile(f.target, []byte(f.text), 0o644); err != nil { //nolint:gosec // a unit and a menu entry, no secret
			return err
		}
	}

	for _, args := range [][]string{
		{userUnits, "daemon-reload"},
		{userUnits, "enable", "pixel-cloud-owner.service"},
		{userUnits, "restart", "pixel-cloud-owner.service"},
	} {
		if err := run(context.Background(), "systemctl", args, nil, io.Discard); err != nil {
			return err
		}
	}

	return nil
}

// InstallTimer writes the daily backup systemd user units and enables the timer.
func InstallTimer(exe, dir string, run RunFunc) error {
	if err := checkUnitPaths(exe, dir); err != nil {
		return err
	}

	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}

	units := filepath.Join(config, "systemd", "user")
	if err := os.MkdirAll(units, 0o755); err != nil { //nolint:gosec // owner-local directory
		return err
	}

	service, timer := backup.TimerUnits(exe, dir)
	if err := os.WriteFile(filepath.Join(units, "pixel-cloud-backup.service"), []byte(service), 0o644); err != nil { //nolint:gosec // unit file, no secret
		return err
	}

	if err := os.WriteFile(filepath.Join(units, "pixel-cloud-backup.timer"), []byte(timer), 0o644); err != nil { //nolint:gosec // unit file, no secret
		return err
	}

	for _, args := range [][]string{{userUnits, "daemon-reload"}, {userUnits, "enable", "--now", "pixel-cloud-backup.timer"}} {
		if err := run(context.Background(), "systemctl", args, nil, io.Discard); err != nil {
			return err
		}
	}

	return nil
}

// TimerActive reports whether pixel-cloud-backup.timer is active.
func TimerActive(run RunFunc) bool {
	return run(context.Background(), "systemctl", []string{userUnits, "is-active", "--quiet", "pixel-cloud-backup.timer"}, nil, io.Discard) == nil
}

func checkUnitPaths(exe, dir string) error {
	if !filepath.IsAbs(exe) || !filepath.IsAbs(dir) {
		return errors.New("the unit needs the full paths of pixel-cloud-owner and the owner's directory")
	}

	if strings.ContainsAny(exe+dir, " \t\n\"'\\%") {
		return errors.New("the paths of pixel-cloud-owner and the owner's directory must not hold spaces, quotes or %")
	}

	return nil
}
