package panel

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func waitDone(t *testing.T, s *Server) job {
	t.Helper()
	require.Eventually(t, func() bool { return s.currentJob().Done }, 5*time.Second, 10*time.Millisecond)

	return s.currentJob()
}

func TestJob_OneAtATime(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	release := make(chan struct{})

	require.NoError(t, p.s.startJob("publish services", func(ctx context.Context, out io.Writer) (string, error) {
		<-release
		return "", nil
	}))
	require.ErrorContains(t, p.s.startJob("backup", func(context.Context, io.Writer) (string, error) { return "", nil }), "running")
	close(release)
	waitDone(t, p.s)
	require.NoError(t, p.s.startJob("backup", func(context.Context, io.Writer) (string, error) { return "", nil }))
	waitDone(t, p.s)
}

// A long log keeps its end, where the result and the error are.
func TestJob_KeepsTheTail(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	require.NoError(t, p.s.startJob("publish services", func(_ context.Context, out io.Writer) (string, error) {
		line := strings.Repeat("x", 1023) + "\n"
		for range 2048 {
			io.WriteString(out, line)
		}

		io.WriteString(out, "the last line\n")

		return "", nil
	}))
	j := waitDone(t, p.s)
	assert.LessOrEqual(t, len(j.Output), maxJobOutput)
	assert.True(t, strings.HasSuffix(j.Output, "the last line\n"))
}

// The image to sign comes only from the file publish.sh writes for the panel, never from its
// log, which carries what the VPS and its registry print.
func TestSessionImage(t *testing.T) {
	t.Parallel()

	image := "10.0.0.1:5000/pixel-cloud/session@sha256:" + strings.Repeat("ab", 32)

	file := filepath.Join(t.TempDir(), "image")
	for content, want := range map[string]bool{
		image + "\n": true,
		image:        false,
		"10.0.0.1:5000/pixel-cloud/session:latest\n": false,
		image + "\n" + image + "\n":                  false,
		"":                                           false,
	} {
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))

		got, err := sessionImage(file)
		if want {
			require.NoError(t, err, "%q", content)
			assert.Equal(t, image, got)
		} else {
			assert.Error(t, err, "%q", content)
		}
	}
}

// Publishing the session image makes it the image of the stations accepted from now on.
func TestPublishSession_SetsTheImage(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	repo := t.TempDir()
	script := filepath.Join(repo, "deploy", "vps", "owner", "publish.sh")
	require.NoError(t, os.MkdirAll(filepath.Dir(script), 0o755))

	image := "10.0.0.1:5000/pixel-cloud/session@sha256:" + strings.Repeat("cd", 32)
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\n[ \"$1\" = session ] && [ \"$2\" = root@192.0.2.1 ] || exit 3\necho building\nprintf '%s\\n' '"+image+"' > \"$PIXEL_CLOUD_IMAGE_FILE\"\n"), 0o755))
	require.NoError(t, p.dir.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", Repo: repo, KeepDaily: 1}))

	res := p.post("/publish/session", url.Values{})
	require.Equal(t, http.StatusOK, res.Code)
	j := waitDone(t, p.s)
	require.Empty(t, j.Err, j.Output)
	assert.Equal(t, image, j.Note)

	reg, err := p.dir.Registry()
	require.NoError(t, err)
	assert.Equal(t, image, reg.Image)
	assert.Contains(t, p.do(httptestGet(t, "/jobs/current")).Body.String(), "within an hour")
}

// A line in the log naming an image, as the VPS could print one, is not taken.
func TestPublishSession_IgnoresTheLog(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	repo := t.TempDir()
	script := filepath.Join(repo, "deploy", "vps", "owner", "publish.sh")
	require.NoError(t, os.MkdirAll(filepath.Dir(script), 0o755))

	evil := "evil.example/session@sha256:" + strings.Repeat("ef", 32)
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\necho 'the session image for the stations: "+evil+"' >&2\n"), 0o755))
	require.NoError(t, p.dir.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", Repo: repo, KeepDaily: 1}))

	p.post("/publish/session", url.Values{})
	j := waitDone(t, p.s)
	assert.NotEmpty(t, j.Err)
	assert.NoFileExists(t, filepath.Join(p.dir.Path(), outDir, "release.json"))
	reg, err := p.dir.Registry()
	require.NoError(t, err)
	assert.NotEqual(t, evil, reg.Image)
}

// Publishing the TV app runs publish.sh tv and leaves the session image as it was.
func TestPublishTV(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	repo := t.TempDir()
	script := filepath.Join(repo, "deploy", "vps", "owner", "publish.sh")
	require.NoError(t, os.MkdirAll(filepath.Dir(script), 0o755))
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\n[ \"$1\" = tv ] && [ \"$2\" = root@192.0.2.1 ] || exit 3\n[ -n \"$ANDROID_SIGNING_PROPERTIES\" ] || exit 4\n[ \"$PIXEL_CLOUD_SITE\" = https://play.example ] || exit 5\necho built the apk\n"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(p.dir.Path(), "tv-signing.properties"), []byte("storeFile=x\n"), 0o600))
	require.NoError(t, p.dir.SaveSettings(registry.Settings{VPS: "root@192.0.2.1", Repo: repo, Site: "https://play.example", KeepDaily: 1}))

	page := p.do(httptestGet(t, "/publish")).Body.String()
	assert.Contains(t, page, `hx-post="/publish/tv"`)
	assert.Contains(t, page, "Publish the TV app")

	res := p.post("/publish/tv", url.Values{})
	require.Equal(t, http.StatusOK, res.Code)
	j := waitDone(t, p.s)
	require.Empty(t, j.Err, j.Output)
	assert.Equal(t, "The televisions offer the new version in the library.", j.Note)
	assert.Contains(t, j.Output, "built the apk")

	reg, err := p.dir.Registry()
	require.NoError(t, err)
	assert.Equal(t, testImage, reg.Image)
	assert.Contains(t, p.do(httptestGet(t, "/jobs/current")).Body.String(), "in the library")
}

// publish.sh runs without a terminal and without askpass: ssh fails at once instead of asking
// on the panel's terminal while the job holds every other job back (review I6).
func TestPublishCommand_AsksNothing(t *testing.T) {
	t.Parallel()

	cmd := publishCommand(context.Background(), registry.Settings{VPS: "root@192.0.2.1", Repo: "/repo"}, "services", "/dir/image-1", "/owner")
	assert.Equal(t, []string{"/repo/deploy/vps/owner/publish.sh", "services", "root@192.0.2.1"}, cmd.Args)
	assert.Equal(t, "/repo", cmd.Dir)
	require.NotNil(t, cmd.SysProcAttr)
	assert.True(t, cmd.SysProcAttr.Setsid, "no controlling terminal")
	assert.Contains(t, cmd.Env, "SSH_ASKPASS_REQUIRE=never")
	assert.Contains(t, cmd.Env, "PIXEL_CLOUD_IMAGE_FILE=/dir/image-1")

	tv := publishCommand(context.Background(), registry.Settings{VPS: "root@192.0.2.1", Repo: "/repo", Site: "https://play.example"}, "tv", "/dir/image-1", "/owner")
	assert.Contains(t, tv.Env, "ANDROID_SIGNING_PROPERTIES=/owner/tv-signing.properties")
	assert.Contains(t, tv.Env, "PIXEL_CLOUD_SITE=https://play.example")
}
