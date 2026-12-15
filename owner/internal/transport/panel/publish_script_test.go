package panel

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// publishTV runs the repository's publish.sh tv in a throwaway checkout, the way the panel's
// service does: no Android variable in the environment and a home without the operator's
// shell. mise is a stub that stops the build, so the run ends right after the SDK is chosen.
func publishTV(t *testing.T, localProperties string) (string, string, error) {
	t.Helper()
	repo, home, bin := t.TempDir(), t.TempDir(), t.TempDir()
	src, err := os.ReadFile("../../../../deploy/vps/owner/publish.sh")
	require.NoError(t, err)

	script := filepath.Join(repo, "deploy", "vps", "owner", "publish.sh")
	require.NoError(t, os.MkdirAll(filepath.Dir(script), 0o755))
	require.NoError(t, os.WriteFile(script, src, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "tv-native"), 0o755))

	if localProperties != "" {
		require.NoError(t, os.WriteFile(filepath.Join(repo, "tv-native", "local.properties"), []byte(localProperties), 0o644))
	}

	signing := filepath.Join(home, "tv-signing.properties")
	require.NoError(t, os.WriteFile(signing, []byte("storeFile=x\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "mise"), []byte("#!/bin/sh\necho the build ran\nexit 7\n"), 0o755))

	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "x"}} {
		git := exec.CommandContext(t.Context(), "git", args...)
		git.Dir = repo
		out, gitErr := git.CombinedOutput()
		require.NoError(t, gitErr, string(out))
	}

	cmd := exec.CommandContext(t.Context(), script, "tv", "root@192.0.2.1")
	cmd.Dir = repo
	cmd.Env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"PIXEL_CLOUD_SITE=https://play.example",
		"ANDROID_SIGNING_PROPERTIES=" + signing,
	}
	out, err := cmd.CombinedOutput()
	written, _ := os.ReadFile(filepath.Join(repo, "tv-native", "local.properties"))

	return string(out), string(written), err
}

// The sdk.dir the operator wrote once stays: the panel's service has no ANDROID_SDK_ROOT, and a
// guessed default in its place left the build without an SDK.
func TestPublishScriptTV_KeepsTheOperatorsSDK(t *testing.T) {
	t.Parallel()
	sdk := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(sdk, "build-tools"), 0o755))

	out, written, err := publishTV(t, "sdk.dir="+sdk+"\n")
	require.Error(t, err)
	assert.Contains(t, out, "the build ran")
	assert.Equal(t, "sdk.dir="+sdk+"\n", written)
}

// Without an SDK anywhere the script says where to set one before it builds.
func TestPublishScriptTV_NamesAMissingSDK(t *testing.T) {
	t.Parallel()
	out, written, err := publishTV(t, "")
	require.Error(t, err)
	assert.Contains(t, out, "no Android SDK at")
	assert.NotContains(t, out, "the build ran")
	assert.Empty(t, written)
}
