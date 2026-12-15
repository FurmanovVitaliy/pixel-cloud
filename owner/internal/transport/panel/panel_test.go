package panel

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

const (
	testHost  = "127.0.0.1:41234"
	testImage = "registry.local/pixel-cloud/session@sha256:" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

type testPanel struct {
	t      *testing.T
	s      *Server
	dir    *ownerdir.Dir
	cookie *http.Cookie
}

func newPanel(t *testing.T) *testPanel {
	t.Helper()
	path := filepath.Join(t.TempDir(), "owner")
	_, err := ownerdir.Init(path, registry.InitParams{
		Endpoint: "vps.example:51820", ServerKey: base64.StdEncoding.EncodeToString(make([]byte, 32)),
		Network: "10.0.0.1/24", HubPort: 44046, Image: testImage,
	})
	require.NoError(t, err)

	dir := ownerdir.Open(path)
	s, loginPath, err := New(dir, testHost)
	require.NoError(t, err)
	p := &testPanel{t: t, s: s, dir: dir}

	res := p.do(httptest.NewRequestWithContext(t.Context(), http.MethodGet, loginPath, http.NoBody))
	require.Equal(t, http.StatusSeeOther, res.Code)
	cookies := res.Result().Cookies()
	require.Len(t, cookies, 1)
	assert.True(t, cookies[0].HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, cookies[0].SameSite)
	p.cookie = cookies[0]

	return p
}

// do sends a request as the panel's own page would, from its address.
func (p *testPanel) do(r *http.Request) *httptest.ResponseRecorder {
	r.Host = testHost
	if r.Method == http.MethodPost && r.Header.Get("Origin") == "" {
		r.Header.Set("Origin", "http://"+testHost)
	}

	if p.cookie != nil {
		r.AddCookie(p.cookie)
	}

	w := httptest.NewRecorder()
	p.s.ServeHTTP(w, r)

	return w
}

func (p *testPanel) post(path string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(p.t.Context(), http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return p.do(r)
}

func publicKey(t *testing.T) string {
	t.Helper()

	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

// The link pixel-cloud-owner prints logs in once; nothing answers without its session.
func TestLogin_OnceAndOnlyWithTheSession(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	cookie := p.cookie
	p.cookie = nil

	res := p.do(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	assert.Equal(t, http.StatusUnauthorized, res.Code)
	res = p.do(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/login?token=", http.NoBody))
	assert.Equal(t, http.StatusUnauthorized, res.Code)

	p.cookie = &http.Cookie{Name: sessionCookie, Value: "guess"}
	assert.Equal(t, http.StatusUnauthorized, p.do(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)).Code)

	p.cookie = cookie
	res = p.do(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	assert.Equal(t, http.StatusOK, res.Code)
	assert.Contains(t, res.Body.String(), "Stations")
}

func TestLogin_TokenIsUsedOnce(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "owner")
	s, loginPath, err := New(ownerdir.Open(path), testHost)
	require.NoError(t, err)
	p := &testPanel{t: t, s: s}
	assert.Equal(t, http.StatusSeeOther, p.do(httptest.NewRequestWithContext(t.Context(), http.MethodGet, loginPath, http.NoBody)).Code)
	assert.Equal(t, http.StatusUnauthorized, p.do(httptest.NewRequestWithContext(t.Context(), http.MethodGet, loginPath, http.NoBody)).Code)
}

// A page reached under another name (DNS rebinding) or a change sent from another page (CSRF)
// is refused, even with the session.
func TestRefusesOtherHostsAndOrigins(t *testing.T) {
	t.Parallel()
	p := newPanel(t)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	r.AddCookie(p.cookie)
	r.Host = "evil.example:41234"
	w := httptest.NewRecorder()
	p.s.ServeHTTP(w, r)
	assert.Equal(t, http.StatusForbidden, w.Code)

	for _, origin := range []string{"", "http://evil.example", "http://127.0.0.1:1"} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/stations/revoke", strings.NewReader("name=x"))
		r.AddCookie(p.cookie)

		r.Host = testHost
		if origin != "" {
			r.Header.Set("Origin", origin)
		}

		w := httptest.NewRecorder()
		p.s.ServeHTTP(w, r)
		assert.Equal(t, http.StatusForbidden, w.Code, "origin %q", origin)
	}
}

func TestDownload_OnlyTheFilesItMade(t *testing.T) {
	t.Parallel()

	p := newPanel(t)
	for _, path := range []string{"/out/..%2Fowner.key", "/out/.hidden", "/out/missing.peer"} {
		assert.Equal(t, http.StatusNotFound, p.do(httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)).Code, path)
	}
}

func httptestGet(t *testing.T, path string) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
}
