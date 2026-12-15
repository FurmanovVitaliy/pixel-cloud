package panel

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
)

func TestLogsPage_NoVPS(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	p.s.shell = func() (ssh.Shell, error) { return nil, ownerdir.ErrNoVPS }

	res := p.do(httptestGet(t, "/logs"))
	require.Equal(t, http.StatusOK, res.Code)
	assert.Contains(t, res.Body.String(), "No VPS in the")
}

// The form's choices reach journalctl, and an error line is marked.
func TestLogLines_ShowsTheService(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)
	fake.Answers["journalctl CONTAINER_NAME=pixel-cloud-caddy-1 -o json --output-fields=__REALTIME_TIMESTAMP,MESSAGE --no-pager -n 100"] =
		`{"__REALTIME_TIMESTAMP":"1795144435482719","MESSAGE":"{\"level\":\"error\",\"msg\":\"dial refused\"}"}` + "\n"

	res := p.do(httptestGet(t, "/logs/lines?service=caddy&lines=100&follow=1"))
	require.Equal(t, http.StatusOK, res.Code)
	body := res.Body.String()
	assert.Contains(t, body, `<li class="error">`)
	assert.Contains(t, body, "dial refused")
	assert.Contains(t, body, `hx-trigger="every 3s"`)
	assert.NotContains(t, body, "<html")
}

func TestLogLines_RefusesAnUnknownService(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	fake := withVPS(t, p)

	res := p.do(httptestGet(t, "/logs/lines?service=hub%3Breboot"))
	assert.Contains(t, res.Body.String(), "no service")
	assert.Empty(t, fake.Commands)
}

// The pages with data poll themselves; a failure marks the block so the page keeps
// what it showed.
func TestLivePages(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	p.s.shell = func() (ssh.Shell, error) { return nil, ownerdir.ErrNoVPS }

	for _, path := range []string{"/", "/sessions", "/users", "/logins", "/invites"} {
		body := p.do(httptestGet(t, path)).Body.String()
		assert.Contains(t, body, `hx-trigger="every 5s, panel:changed from:body"`, path)
		assert.Contains(t, body, `hx-get="`+path+`"`, path)
	}

	assert.Contains(t, p.do(httptestGet(t, "/users")).Body.String(), "data-failed")
}
