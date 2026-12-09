package ownerdir

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A checkout of the repository, as the settings require for publish.sh.
func newRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	script := filepath.Join(repo, "deploy", "vps", "owner", "publish.sh")
	require.NoError(t, os.MkdirAll(filepath.Dir(script), 0o755))
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755))

	return repo
}

func TestSettings_Defaults(t *testing.T) {
	t.Parallel()
	s, err := newDir(t).Settings()
	require.NoError(t, err)
	assert.Equal(t, registry.Settings{KeepDaily: 14, KeepWeekly: 8, KeepMonthly: 12}, s)
}

// A value that would turn into an option of ssh or restic, or a repository that is not the
// checkout, is not saved.
func TestSettings_RefusesInjection(t *testing.T) {
	t.Parallel()
	good := registry.Settings{VPS: "root@192.0.2.1", Repo: newRepo(t), Restic: "/srv/alice/backups", KeepDaily: 14, KeepWeekly: 8, KeepMonthly: 12}
	require.NoError(t, good.Check())

	for name, change := range map[string]func(*registry.Settings){
		"ssh option":        func(s *registry.Settings) { s.VPS = "-oProxyCommand=x" },
		"shell in the host": func(s *registry.Settings) { s.VPS = "root@host;rm" },
		"space in the host": func(s *registry.Settings) { s.VPS = "root@ho st" },
		"host as option":    func(s *registry.Settings) { s.VPS = "root@-oProxyCommand=x" },
		"relative repo":     func(s *registry.Settings) { s.Repo = "pixel-cloud" },
		"not the checkout":  func(s *registry.Settings) { s.Repo = t.TempDir() },
		"restic option":     func(s *registry.Settings) { s.Restic = "-r/x" },
		"keeps nothing":     func(s *registry.Settings) { s.KeepDaily, s.KeepWeekly, s.KeepMonthly = 0, 0, 0 },
		"negative keep":     func(s *registry.Settings) { s.KeepWeekly = -1 },
		"backup key option": func(s *registry.Settings) { s.BackupKey = "-i" },
	} {
		s := good
		change(&s)
		require.Error(t, s.Check(), name)
	}

	empty := registry.Settings{KeepDaily: 1}
	assert.NoError(t, empty.Check(), "a setting left empty is not used yet")
}

func TestSettings_SavedPrivate(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	s := registry.Settings{VPS: "root@192.0.2.1", Repo: newRepo(t), Restic: "/srv/alice/backups", KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 6}
	require.NoError(t, d.SaveSettings(s))
	info, err := os.Stat(filepath.Join(d.Path(), "settings.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	got, err := d.Settings()
	require.NoError(t, err)
	assert.Equal(t, s, got)

	s.VPS = "-oProxyCommand=x"
	require.Error(t, d.SaveSettings(s))
	got, err = d.Settings()
	require.NoError(t, err)
	assert.Equal(t, "root@192.0.2.1", got.VPS, "a refused setting leaves the saved ones")
}

func TestResticPassword(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	assert.False(t, d.HasResticPassword())
	require.Error(t, d.SetResticPassword(""))
	require.NoError(t, d.SetResticPassword("correct horse"))
	assert.True(t, d.HasResticPassword())
	info, err := os.Stat(d.ResticPasswordFile())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	data, err := os.ReadFile(d.ResticPasswordFile())
	require.NoError(t, err)
	assert.Equal(t, "correct horse", string(data), "restic reads the file whole: no newline added")
}

func TestVPS_NeedsTheSetting(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	_, err := d.VPS()
	require.ErrorContains(t, err, "settings")

	require.NoError(t, d.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", KeepDaily: 1}))
	sh, err := d.VPS()
	require.NoError(t, err)
	args, err := sh.Args("true")
	require.NoError(t, err)
	assert.Equal(t, []string{"--", "root@192.0.2.1", "true"}, args[len(args)-3:])
}

// restic takes the repository from the environment, where no shell expands "~": a relative
// path names another repository for the panel and for the timer (review I5).
func TestSettings_ResticNeedsAFullPathOrURL(t *testing.T) {
	t.Parallel()

	for _, restic := range []string{"~/pixel-cloud-backups", "backups", "./b"} {
		require.Error(t, registry.Settings{Restic: restic, KeepDaily: 1}.Check(), restic)
	}

	for _, restic := range []string{"/srv/alice/b", "sftp:me@host:/b", "rest:https://host/b"} {
		assert.NoError(t, registry.Settings{Restic: restic, KeepDaily: 1}.Check(), restic)
	}
}
