package ownerdir

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultDir(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/cfg")
	assert.Equal(t, "/tmp/cfg/pixel-cloud-owner", DefaultDir())

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	assert.Equal(t, "pixel-cloud-owner", DefaultDir())
}

func TestDir_OperationsAndErrors(t *testing.T) {
	t.Parallel()

	d := newDir(t)
	empty := Open(t.TempDir())

	// SetImage
	require.Error(t, d.SetImage("latest"))
	require.Error(t, empty.SetImage(testImage))
	require.NoError(t, d.SetImage(testImage))

	// Sign
	target := filepath.Join(t.TempDir(), "bin")
	require.NoError(t, os.WriteFile(target, []byte("hello"), 0o600))
	require.NoError(t, d.Sign(target))
	assert.FileExists(t, target+".sig")
	require.Error(t, d.Sign(filepath.Join(t.TempDir(), "missing")))
	require.Error(t, empty.Sign(target))

	// ServiceCerts
	names, err := d.ServiceCerts()
	require.NoError(t, err)
	assert.Len(t, names, 6)

	_, err = empty.ServiceCerts()
	require.Error(t, err)

	badCADir := newDir(t)
	require.NoError(t, os.WriteFile(badCADir.file(caCertFile), []byte("bad"), 0o600))
	_, err = badCADir.ServiceCerts()
	require.Error(t, err)
	require.NoError(t, os.Remove(badCADir.file(caCertFile)))
	_, err = badCADir.ServiceCerts()
	require.Error(t, err)

	badNetDir := newDir(t)
	reg, err := badNetDir.Registry()
	require.NoError(t, err)

	reg.Network = "bad"
	require.NoError(t, saveRegistry(badNetDir.Path(), reg))
	_, err = badNetDir.ServiceCerts()
	require.Error(t, err)

	// InitRestic
	d.run = func(_ context.Context, name string, args, _ []string, _ io.Writer) error {
		assert.Equal(t, "restic", name)
		assert.Equal(t, []string{"init"}, args)

		return nil
	}

	require.Error(t, empty.InitRestic(context.Background(), io.Discard))
	require.NoError(t, d.SaveSettings(registry.Settings{Restic: "/b", KeepDaily: 1}))
	require.NoError(t, d.SetResticPassword("pw"))
	require.NoError(t, d.InitRestic(context.Background(), io.Discard))

	// Revoke / Forget / PanelCert / Settings / VPS / Admit / Certify / StationTrusted errors
	require.Error(t, empty.Revoke("x"))
	require.Error(t, d.Revoke("missing"))
	require.Error(t, empty.Forget("x"))
	require.Error(t, d.Forget("missing"))

	_, _, _, err = empty.PanelCert()
	require.Error(t, err)
	badKeyDir := newDir(t)
	require.NoError(t, os.Remove(badKeyDir.file(caKeyFile)))
	_, _, _, err = badKeyDir.PanelCert()
	require.Error(t, err)
	badKeyDir2 := newDir(t)
	require.NoError(t, os.WriteFile(badKeyDir2.file(caKeyFile), []byte("bad"), 0o600))
	_, _, _, err = badKeyDir2.PanelCert()
	require.Error(t, err)

	require.NoError(t, os.WriteFile(empty.file(settingsFile), []byte("{"), 0o600))
	_, err = empty.Settings()
	require.Error(t, err)
	_, err = empty.VPS()
	require.Error(t, err)
	require.Error(t, d.SaveSettings(registry.Settings{KeepDaily: -1}))
	require.NoError(t, os.WriteFile(empty.file(settingsFile), []byte(`{"vps":"bad","keep_daily":1}`), 0o600))
	_, err = empty.VPS()
	require.Error(t, err)

	_, err = empty.Admit("a", publicKey(t), files{}.deliver)
	require.Error(t, err)
	badOwner := newDir(t)
	require.NoError(t, os.WriteFile(badOwner.file(ownerKeyFile), []byte("bad\n"), 0o600))
	_, err = badOwner.CertifyStation("a", "id", "fp", false)
	require.Error(t, err)
	_, err = badOwner.StationTrusted(nil, "a", "id", "fp")
	require.Error(t, err)

	// Damaged owner key (wrong length)
	require.NoError(t, os.WriteFile(badOwner.file(ownerKeyFile), []byte(base64.StdEncoding.EncodeToString([]byte("short"))+"\n"), 0o600))
	_, err = readOwnerKey(badOwner.Path())
	require.Error(t, err)

	// MakeBackupKey errors
	d.run = func(context.Context, string, []string, []string, io.Writer) error { return errors.New("keygen") }
	_, err = empty.MakeBackupKey()
	require.Error(t, err)
	dBadKey := newDir(t)
	require.NoError(t, os.WriteFile(dBadKey.file(backupKeyFile), []byte("priv"), 0o600))
	_, err = dBadKey.MakeBackupKey()
	require.Error(t, err)
	require.NoError(t, os.WriteFile(dBadKey.file(backupKeyFile+".pub"), []byte("bad\n"), 0o600))
	_, err = dBadKey.MakeBackupKey()
	require.Error(t, err)
	require.NoError(t, os.WriteFile(dBadKey.file(backupKeyFile+".pub"), []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample\n"), 0o600))
	require.NoError(t, os.WriteFile(dBadKey.file(settingsFile), []byte("{"), 0o600))
	_, err = dBadKey.MakeBackupKey()
	require.Error(t, err)

	// Snapshots when resticEnv fails or restic fails
	_, err = empty.Snapshots(context.Background())
	require.Error(t, err)

	dSnapErr := backupDir(t)
	dSnapErr.run = func(context.Context, string, []string, []string, io.Writer) error { return errors.New("restic fail") }
	_, err = dSnapErr.Snapshots(context.Background())
	require.Error(t, err)

	// backupSSH with BackupKey set
	sWithKey := dSnapErr
	require.NoError(t, sWithKey.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", BackupKey: "/k/key", KeepDaily: 1}))
	assert.Contains(t, BackupCommandsFor(t, sWithKey)[0], "/k/key")

	// MakeBackupKey when ssh-keygen fails
	dKeyFail := newDir(t)
	dKeyFail.run = func(context.Context, string, []string, []string, io.Writer) error { return errors.New("keygen fail") }
	_, err = dKeyFail.MakeBackupKey()
	require.Error(t, err)

	// ServiceCerts when registry.json is missing
	noReg := newDir(t)
	require.NoError(t, os.Remove(noReg.file(registryFile)))
	_, err = noReg.ServiceCerts()
	require.Error(t, err)

	// Init when owner.key already exists
	_, err = Init(d.Path(), registry.InitParams{Endpoint: "198.51.100.1:1", ServerKey: "AAAA", Network: "10.0.0.1/24", Image: testImage})
	require.Error(t, err)

	// saveRegistry failure in read-only dir
	roSave := newDir(t)
	require.NoError(t, os.Chmod(roSave.Path(), 0o500))
	t.Cleanup(func() { _ = os.Chmod(roSave.Path(), 0o700) })
	require.Error(t, saveRegistry(roSave.Path(), registry.Registry{}))
	// Backup when settings.json is unreadable (is a directory)
	dirSettings := Open(t.TempDir())
	require.NoError(t, os.Mkdir(dirSettings.file(settingsFile), 0o700))
	_, err = dirSettings.Settings()
	require.Error(t, err)
	require.Error(t, dirSettings.Backup(context.Background(), io.Discard))
	require.Error(t, dirSettings.InitRestic(context.Background(), io.Discard))

	// Admit when ca.pem is missing
	noCA := newDir(t)
	require.NoError(t, os.Remove(noCA.file(caCertFile)))
	_, err = noCA.Admit("a", publicKey(t), files{}.deliver)
	require.Error(t, err)

	// Read-only owner dir fails PanelCert/ServiceCerts/SaveSettings writes
	roDir := newDir(t)
	require.NoError(t, os.Chmod(roDir.file("auth.key"), 0o400))
	require.NoError(t, os.Chmod(roDir.Path(), 0o500))
	t.Cleanup(func() { _ = os.Chmod(roDir.Path(), 0o700) })

	_, _, _, err = roDir.PanelCert()
	require.Error(t, err)
	_, err = roDir.ServiceCerts()
	require.Error(t, err)
	require.Error(t, roDir.SaveSettings(registry.Settings{KeepDaily: 1}))

	// Backup when resticEnv or SaveSettings fails
	require.NoError(t, empty.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", KeepDaily: 1}))
	require.Error(t, empty.Backup(context.Background(), io.Discard))

	// Init error branches
	_, err = Init(t.TempDir(), registry.InitParams{Endpoint: "bad"})
	require.Error(t, err)
	notDir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notDir, nil, 0o600))
	_, err = Init(filepath.Join(notDir, "sub"), registry.InitParams{Endpoint: "198.51.100.1:1", ServerKey: "AAAA", Network: "10.0.0.1/24", Image: testImage})
	require.Error(t, err)
	_, err = Init(t.TempDir(), registry.InitParams{Endpoint: "198.51.100.1:1", ServerKey: "AAAA", Network: "10.0.0.0/31", Image: testImage})
	require.Error(t, err)
}

func TestDir_InstallServiceTimerAndDialAdmin(t *testing.T) {
	d := newDir(t)
	config, data := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_DATA_HOME", data)

	d.run = func(context.Context, string, []string, []string, io.Writer) error { return nil }
	require.NoError(t, d.InstallService("/usr/local/bin/pixel-cloud-owner"))
	assert.True(t, d.TimerActive())

	// DialAdmin direct (devAddr) + Alive + Close
	c, err := d.DialAdmin(44048, "127.0.0.1:44048", "hub-admin.sock")
	require.NoError(t, err)
	assert.True(t, c.Alive())
	require.NoError(t, c.Close())

	// DialAdmin errors
	_, err = Open(t.TempDir()).DialAdmin(44048, "127.0.0.1:44048", "hub-admin.sock")
	require.Error(t, err)
	_, err = d.DialAdmin(44048, "", "hub-admin.sock") // no VPS
	require.Error(t, err)

	// DialAdmin over SSH forward (fake ssh in PATH)
	runtime := t.TempDir()
	require.NoError(t, os.Chmod(runtime, 0o700))
	t.Setenv("XDG_RUNTIME_DIR", runtime)

	bin := t.TempDir()
	script := "#!/bin/sh\nsock=\"\"\nfor a in \"$@\"; do case \"$a\" in *:127.0.0.1:*) sock=${a%%:127.0.0.1:*};; esac; done\ntouch \"$sock\"\nexec sleep 10\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	require.NoError(t, d.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", KeepDaily: 1}))
	c2, err := d.DialAdmin(44048, "", "hub-admin.sock")
	require.NoError(t, err)
	assert.True(t, c2.Alive())
	require.NoError(t, c2.Close())
	// After Close (stop canceled), wait briefly until Alive turns false
	for c2.Alive() {
	}

	// PrivateDir failure in DialAdmin
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")

	_, err = d.DialAdmin(44048, "", "hub-admin.sock")
	require.Error(t, err)

	// Invalid CA PEM in DialAdmin
	badCA := newDir(t)
	_, _, _, err = badCA.PanelCert()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(badCA.file(caCertFile), []byte("not pem"), 0o600))
	_, err = badCA.DialAdmin(44048, "127.0.0.1:44048", "hub-admin.sock")
	require.Error(t, err)

	// Invalid keypair in DialAdmin
	badPair := newDir(t)
	_, _, _, err = badPair.PanelCert()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(badPair.file(panelKeyFile), []byte("not key"), 0o600))
	_, err = badPair.DialAdmin(44048, "127.0.0.1:44048", "hub-admin.sock")
	require.Error(t, err)

	// Forward failure in DialAdmin (port 0)
	t.Setenv("XDG_RUNTIME_DIR", runtime)

	_, err = d.DialAdmin(0, "", "hub-admin.sock")
	require.Error(t, err)

	// Silence unused import if any
	_ = strings.TrimSpace
	_ = rand.Reader
}
