package systemd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceUnits(t *testing.T) {
	t.Parallel()

	service, desktop := ServiceUnits("/usr/local/bin/pixel-cloud-owner", "/srv/alice/.config/pixel-cloud-owner",
		`/srv/alice/.local/share/mise/shims:/usr/bin:/odd "100%"\dir`)
	for _, line := range []string{
		"ExecStart=/usr/local/bin/pixel-cloud-owner -dir /srv/alice/.config/pixel-cloud-owner -no-open -listen 127.0.0.1:8740\n",
		`Environment="PATH=/srv/alice/.local/share/mise/shims:/usr/bin:/odd \"100%%\"\\dir"` + "\n",
		"Restart=on-failure\n", "WantedBy=default.target\n",
	} {
		assert.Contains(t, service, line)
	}

	assert.Contains(t, desktop, "Exec=/usr/local/bin/pixel-cloud-owner open\n")

	service, _ = ServiceUnits("/usr/local/bin/pixel-cloud-owner", "/srv/alice/.config/pixel-cloud-owner", "")
	assert.NotContains(t, service, "Environment=")
}

func TestInstallService(t *testing.T) {
	dir := t.TempDir()
	config, data := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("PATH", "/srv/alice/.local/share/mise/shims:/usr/bin")

	var ran [][]string

	run := func(_ context.Context, name string, args, _ []string, _ io.Writer) error {
		ran = append(ran, append([]string{name}, args...))
		return nil
	}

	require.NoError(t, InstallService("/usr/local/bin/pixel-cloud-owner", dir, run))

	unit, err := os.ReadFile(filepath.Join(config, "systemd", "user", "pixel-cloud-owner.service"))
	require.NoError(t, err)
	assert.Contains(t, string(unit), `Environment="PATH=/srv/alice/.local/share/mise/shims:/usr/bin"`,
		"the service builds with the go of the shell it was installed from")
	assert.FileExists(t, filepath.Join(data, "applications", "pixel-cloud-owner.desktop"))
	assert.Equal(t, [][]string{
		{"systemctl", "--user", "daemon-reload"},
		{"systemctl", "--user", "enable", "pixel-cloud-owner.service"},
		// A panel already running takes the new unit and binary.
		{"systemctl", "--user", "restart", "pixel-cloud-owner.service"},
	}, ran)
	require.Error(t, InstallService("pixel-cloud-owner", dir, run), "a relative path does not run from systemd")
	require.Error(t, InstallService("/bin/pixel cloud", dir, run))

	t.Setenv("PATH", "a\nb")
	require.Error(t, InstallService("/usr/local/bin/pixel-cloud-owner", dir, run))

	t.Setenv("PATH", "/usr/bin")
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", t.TempDir())
	require.NoError(t, InstallService("/usr/local/bin/pixel-cloud-owner", dir, run))

	badRun := func(context.Context, string, []string, []string, io.Writer) error { return errors.New("boom") }
	require.Error(t, InstallService("/usr/local/bin/pixel-cloud-owner", dir, badRun))
}

func TestOpenerSocketAndTimerAndExecRun(t *testing.T) {
	// The failures below must not reach the user's own menu or units.
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", "")

	_, err := OpenerSocket()
	require.Error(t, err)

	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")

	sock, err := OpenerSocket()
	require.NoError(t, err)
	assert.Equal(t, "/run/user/1000/pixel-cloud-owner.sock", sock)

	var out bytes.Buffer
	require.NoError(t, ExecRun(context.Background(), "true", nil, []string{"X=1"}, &out))
	require.Error(t, ExecRun(context.Background(), "false", nil, nil, &out))

	dir, config := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)

	okRun := func(context.Context, string, []string, []string, io.Writer) error { return nil }
	badRun := func(context.Context, string, []string, []string, io.Writer) error { return errors.New("boom") }

	require.NoError(t, InstallTimer("/usr/local/bin/pixel-cloud-owner", dir, okRun))
	assert.True(t, TimerActive(okRun))
	assert.False(t, TimerActive(badRun))
	require.Error(t, InstallTimer("rel", dir, okRun))
	require.Error(t, InstallTimer("/usr/local/bin/pixel-cloud-owner", dir, badRun))

	// XDG_CONFIG_HOME pointing to a regular file fails MkdirAll; empty XDG_CONFIG_HOME + HOME fails UserConfigDir.
	notDir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notDir, nil, 0o600))
	t.Setenv("XDG_CONFIG_HOME", notDir)
	require.Error(t, InstallTimer("/usr/local/bin/pixel-cloud-owner", dir, okRun))
	require.Error(t, InstallService("/usr/local/bin/pixel-cloud-owner", dir, okRun))

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	require.Error(t, InstallTimer("/usr/local/bin/pixel-cloud-owner", dir, okRun))
	require.Error(t, InstallService("/usr/local/bin/pixel-cloud-owner", dir, okRun))

	roCfg := t.TempDir()
	roUnits := filepath.Join(roCfg, "systemd", "user")
	require.NoError(t, os.MkdirAll(roUnits, 0o700))
	require.NoError(t, os.Chmod(roUnits, 0o500))
	t.Cleanup(func() { _ = os.Chmod(roUnits, 0o700) })
	t.Setenv("XDG_CONFIG_HOME", roCfg)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	require.Error(t, InstallTimer("/usr/local/bin/pixel-cloud-owner", dir, okRun))
	require.Error(t, InstallService("/usr/local/bin/pixel-cloud-owner", dir, okRun))

	// Fail UserHomeDir when XDG_DATA_HOME and HOME are empty.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	require.Error(t, InstallService("/usr/local/bin/pixel-cloud-owner", dir, okRun))

	// Fail second WriteFile in InstallTimer (pixel-cloud-backup.timer read-only).
	roTimerCfg := t.TempDir()
	roTimerUnits := filepath.Join(roTimerCfg, "systemd", "user")
	require.NoError(t, os.MkdirAll(roTimerUnits, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(roTimerUnits, "pixel-cloud-backup.timer"), []byte("x"), 0o400))
	t.Setenv("XDG_CONFIG_HOME", roTimerCfg)
	require.Error(t, InstallTimer("/usr/local/bin/pixel-cloud-owner", dir, okRun))
}

// A unit that cannot be written leaves the menu entry as it was: an install that fails never
// points the owner's menu at another binary.
func TestInstallService_AFailedUnitLeavesTheMenu(t *testing.T) {
	data := t.TempDir()
	notDir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notDir, nil, 0o600))
	t.Setenv("XDG_CONFIG_HOME", notDir)
	t.Setenv("XDG_DATA_HOME", data)

	run := func(context.Context, string, []string, []string, io.Writer) error { return nil }

	for range 20 {
		require.Error(t, InstallService("/usr/local/bin/pixel-cloud-owner", t.TempDir(), run))
		assert.NoFileExists(t, filepath.Join(data, "applications", "pixel-cloud-owner.desktop"))
	}
}
