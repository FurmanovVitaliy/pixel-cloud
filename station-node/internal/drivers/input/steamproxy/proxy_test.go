package steamproxy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidID(t *testing.T) {
	t.Parallel()

	assert.True(t, ValidID("session-1"))
	assert.True(t, ValidID("A_b-9"))
	assert.False(t, ValidID(""))
	assert.False(t, ValidID("../etc"))
	assert.False(t, ValidID("a/b"))
	assert.False(t, ValidID(strings.Repeat("a", 65)))
}

func TestUdevRuleCarriesTheSeatAndThePublish(t *testing.T) {
	t.Parallel()

	rule := UdevRule("pixelcloud", "pixelcloud-game")

	assert.Contains(t, rule, `GROUP="pixelcloud"`)
	assert.Contains(t, rule, `KERNEL=="cuse"`)
	assert.Contains(t, rule, `KERNEL=="pcuinput-*", SUBSYSTEM=="cuse", GROUP="pixelcloud-game"`)
	assert.Contains(t, rule, `ATTRS{phys}=="pixelcloud/*"`)
	assert.Contains(t, rule, `ENV{ID_SEAT}="seat-pixelcloud"`)
	assert.Contains(t, rule, PublishPath+` %k`)
	assert.NotContains(t, rule, "%%")
	assert.NotContains(t, rule, "seat0")
}

func TestPublishScriptRejectsWhatIsNotASessionEvent(t *testing.T) {
	t.Parallel()

	script := PublishScript("pixelcloud-game")
	assert.Contains(t, script, "stat -c '%t'")
	assert.Contains(t, script, "stat -c '%T'")
	assert.NotContains(t, script, "%%")

	dir := t.TempDir()
	path := filepath.Join(dir, "input-publish")
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755))

	for _, arg := range []string{"", "mice", "../event1", "event", "event123456"} {
		cmd := exec.CommandContext(t.Context(), path, arg)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "%q: %s", arg, out)
	}
}

func TestTmpfilesLandsOnDev(t *testing.T) {
	t.Parallel()

	text := Tmpfiles("pixelcloud", "pixelcloud-game")
	assert.Contains(t, text, "d /dev/pixel-cloud-steam 0750 pixelcloud pixelcloud-game - -")
	assert.NotContains(t, text, "/run/")
}

func TestMountNodevFollowsTheLongestMount(t *testing.T) {
	t.Parallel()

	//nolint:dupword // "tmpfs tmpfs" is the mount table's own type and source
	info := "" +
		"36 35 0:26 / /run rw,nosuid,nodev shared:1 - tmpfs tmpfs rw,mode=755\n" +
		"37 35 0:7 / /dev rw,nosuid shared:2 - devtmpfs dev rw,mode=755\n" +
		"38 37 0:26 / /dev/pixel-cloud-steam rw,nosuid,nodev - tmpfs tmpfs rw\n"

	assert.True(t, mountNodev(info, "/run/pixel-cloud-station/steam-input/s"))
	assert.False(t, mountNodev(info, "/dev/pixel-cloud-steam-other"))
	assert.True(t, mountNodev(info, "/dev/pixel-cloud-steam/session"))
	assert.True(t, mountNodev(info, "/nowhere"))
}

func TestProxyELF(t *testing.T) {
	t.Parallel()

	assert.True(t, len(proxyELF) > 4 && string(proxyELF[:4]) == "\x7fELF", "rebuild with build.sh and commit the ELF")
}

// The driver's directory of a session is under InputRoot, named by the session.
func TestDriver_Dir(t *testing.T) {
	t.Parallel()

	assert.Equal(t, InputRoot+"/s-1", Driver{}.Dir("s-1"))
	assert.Equal(t, ValidID("s-1"), Driver{}.ValidID("s-1"))
}
