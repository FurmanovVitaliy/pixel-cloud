package panel

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The stub mise of publishTV that stops the build, so the run ends right after the SDK is chosen.
const stopBuild = "#!/bin/sh\necho the build ran\nexit 7\n"

// publishTV runs the repository's publish.sh tv in a throwaway checkout, the way the panel's
// service does: no Android variable in the environment and a home without the operator's
// shell. mise and the commands in stubs (name to script) are stubs.
func publishTV(t *testing.T, localProperties, mise string, stubs map[string]string) (string, string, error) {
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
	require.NoError(t, os.WriteFile(filepath.Join(bin, "mise"), []byte(mise), 0o755))

	for name, stub := range stubs {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte(stub), 0o755))
	}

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

	out, written, err := publishTV(t, "sdk.dir="+sdk+"\n", stopBuild, nil)
	require.Error(t, err)
	assert.Contains(t, out, "the build ran")
	assert.Equal(t, "sdk.dir="+sdk+"\n", written)
}

// Without an SDK anywhere the script says where to set one before it builds.
func TestPublishScriptTV_NamesAMissingSDK(t *testing.T) {
	t.Parallel()
	out, written, err := publishTV(t, "", stopBuild, nil)
	require.Error(t, err)
	assert.Contains(t, out, "no Android SDK at")
	assert.NotContains(t, out, "the build ran")
	assert.Empty(t, written)
}

// A build no higher than the version the VPS offers stops before anything is put there: no TV
// would take it, and one from a branch ahead of main would hold the TVs above main.
func TestPublishScriptTV_RefusesAVersionNoHigherThanPublished(t *testing.T) {
	t.Parallel()
	sdk := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(sdk, "build-tools"), 0o755))

	// The build writes the release's metadata as Gradle does, from the tv-native directory.
	build := "#!/bin/sh\nmkdir -p app/build/outputs/apk/release\n" +
		`printf '{"elements":[{"versionCode": 1010}]}' > app/build/outputs/apk/release/output-metadata.json` + "\n"
	put := filepath.Join(t.TempDir(), "put")

	for published, refused := range map[int]bool{1012: true, 1010: true, 1009: false} {
		out, _, err := publishTV(t, "sdk.dir="+sdk+"\n", build, map[string]string{
			"ssh":   fmt.Sprintf("#!/bin/sh\nprintf '{\"versionCode\":%d,\"versionName\":\"0.%d\"}\\n'\n", published, published),
			"rsync": "#!/bin/sh\ntouch " + put + "\nexit 9\n",
		})
		require.Error(t, err)

		if refused {
			assert.Contains(t, out, fmt.Sprintf("the site already offers the TV app %d and this build is 1010", published))
			assert.NoFileExists(t, put)
		} else {
			assert.NotContains(t, out, "the site already offers")
		}
	}
}
