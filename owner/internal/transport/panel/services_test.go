package panel

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	readRedis = "cat '/srv/pixel-cloud/config/redis-auth.conf'"
	redisConf = "bind 127.0.0.1\nrequirepass s3cret-value\n"
)

func sha256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func withShell(p *testPanel, fake *fakeSSH) {
	p.s.shell = func() (ssh.Shell, error) { return fake, nil }
}

// The configuration is shown with its secret as a mark, never the value.
func TestConfigPage_HidesSecrets(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	withShell(p, &fakeSSH{Answers: map[string]string{readRedis: redisConf}})

	body := p.do(httptestGet(t, "/services/redis-auth/config")).Body.String()

	assert.Contains(t, body, "requirepass ‹hidden:1›")
	assert.NotContains(t, body, "s3cret-value")
}

func TestConfigPage_OnlyKnownFiles(t *testing.T) {
	t.Parallel()
	p := newPanel(t)

	assert.Equal(t, 404, p.do(httptestGet(t, "/services/postgres/config")).Code)
}

// Saving puts the secret back, writes the file and gives the editor the file as it is now.
func TestSaveConfig(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := &fakeSSH{Answers: map[string]string{readRedis: redisConf}}
	withShell(p, fake)

	body := p.do(httptestGet(t, "/services/redis-auth/config")).Body.String()
	sum := between(t, body, `name="sum" value="`, `"`)

	body = p.post("/services/config", url.Values{
		"service": {"redis-auth"}, "sum": {sum}, "text": {"bind 127.0.0.2\nrequirepass ‹hidden:1›\n"},
	}).Body.String()

	assert.Contains(t, body, "is saved")
	assert.Contains(t, body, `hx-swap-oob="innerHTML"`)

	var written string

	for command, data := range fake.Stdin {
		if strings.HasPrefix(command, "umask 077; f='/srv/pixel-cloud/config/redis-auth.conf'") {
			written = string(data)
		}
	}

	assert.Equal(t, "bind 127.0.0.2\nrequirepass s3cret-value\n", written)
	assert.NotContains(t, fake.Commands, "docker restart -t 20 pixel-cloud-redis-auth-1")
}

func TestSaveConfig_AndRestart(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := &fakeSSH{Answers: map[string]string{readRedis: redisConf}}
	withShell(p, fake)

	sum := between(t, p.do(httptestGet(t, "/services/redis-auth/config")).Body.String(), `name="sum" value="`, `"`)
	body := p.post("/services/config", url.Values{
		"service": {"redis-auth"}, "sum": {sum}, "text": {"bind 127.0.0.1\nrequirepass ‹hidden:1›\n"}, "restart": {"1"},
	}).Body.String()

	assert.Contains(t, body, "redis-auth restarted")
	assert.Contains(t, fake.Commands, "docker restart -t 20 pixel-cloud-redis-auth-1")
}

func TestRestartService_OnlyKnownServices(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := &fakeSSH{}
	withShell(p, fake)

	assert.Contains(t, p.post("/services/restart", url.Values{"service": {"hub"}}).Body.String(), "hub restarted.")
	assert.Contains(t, p.post("/services/restart", url.Values{"service": {"hub;reboot"}}).Body.String(), "no such service")
	assert.Equal(t, []string{"docker restart -t 20 pixel-cloud-hub-1"}, fake.Commands)
}

func TestServicesPage(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	withShell(p, &fakeSSH{Answers: map[string]string{}})

	body := p.do(httptestGet(t, "/services")).Body.String()

	assert.Contains(t, body, `<td class="name">registry</td>`)
	assert.Contains(t, body, `href="/services/hub/config"`)
	assert.NotContains(t, body, `href="/services/postgres/config"`)
}

func between(t *testing.T, s, from, to string) string {
	t.Helper()

	_, rest, ok := strings.Cut(s, from)
	require.True(t, ok, "no %q", from)

	v, _, ok := strings.Cut(rest, to)
	require.True(t, ok)

	return v
}

// A save of hub.yaml that changes the mode publishes the session image of that mode;
// one that keeps it does not.
func TestSaveConfig_HubModePublishesTheSessionImage(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	repo := t.TempDir()
	script := filepath.Join(repo, "deploy", "vps", "owner", "publish.sh")
	require.NoError(t, os.MkdirAll(filepath.Dir(script), 0o755))

	image := "10.0.0.1:5000/pixel-cloud/session@sha256:" + strings.Repeat("ab", 32)
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\n[ \"$1\" = session ] || exit 3\nprintf '%s\\n' '"+image+"' > \"$PIXEL_CLOUD_IMAGE_FILE\"\n"), 0o755))
	require.NoError(t, p.dir.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", Repo: repo, KeepDaily: 1}))

	read := "cat '/srv/pixel-cloud/config/hub.yaml'"
	hubYAML := "mode: steam\n"
	withShell(p, &fakeSSH{Answers: map[string]string{read: hubYAML}})

	body := p.post("/services/config", url.Values{"service": {"hub"}, "sum": {sha256Hex(hubYAML)}, "text": {"mode: steam # kept\n"}}).Body.String()
	assert.NotContains(t, body, "session image")
	assert.Empty(t, p.s.currentJob().Name)

	body = p.post("/services/config", url.Values{"service": {"hub"}, "sum": {sha256Hex(hubYAML)}, "text": {"mode: circle\n"}}).Body.String()
	assert.Contains(t, body, "The hub&#39;s mode is now circle: the session image of that mode is being published")

	j := waitDone(t, p.s)
	require.Empty(t, j.Err, j.Output)
	assert.Equal(t, "publish session", j.Name)
	assert.Equal(t, image, j.Note)
}

// Without the settings publish.sh needs, the owner is told to publish the image by hand.
func TestSaveConfig_HubModeWithoutSettings(t *testing.T) {
	t.Parallel()
	p := newPanel(t)

	read := "cat '/srv/pixel-cloud/config/hub.yaml'"
	hubYAML := "mode: steam\n"
	withShell(p, &fakeSSH{Answers: map[string]string{read: hubYAML}})

	body := p.post("/services/config", url.Values{"service": {"hub"}, "sum": {sha256Hex(hubYAML)}, "text": {"mode: circle\n"}}).Body.String()
	assert.Contains(t, body, "is not being published")
	assert.Contains(t, body, "publish it from Publish")
}
