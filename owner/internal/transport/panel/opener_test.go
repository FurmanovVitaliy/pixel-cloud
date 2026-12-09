package panel

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
)

// Each login path logs in once, and another one does not use up the first.
func TestLoginPath_EachOnce(t *testing.T) {
	t.Parallel()
	s, first, err := New(ownerdir.Open(filepath.Join(t.TempDir(), "owner")), testHost)
	require.NoError(t, err)

	second, err := s.LoginPath()
	require.NoError(t, err)
	assert.NotEqual(t, first, second)

	p := &testPanel{t: t, s: s}
	for _, path := range []string{second, first} {
		assert.Equal(t, http.StatusSeeOther, p.do(httptestGet(t, path)).Code)
		assert.Equal(t, http.StatusUnauthorized, p.do(httptestGet(t, path)).Code)
	}
}

// The opener's socket is the owner's alone and hands out a path that logs in.
func TestOpener_GivesAWorkingPath(t *testing.T) {
	t.Parallel()
	s, _, err := New(ownerdir.Open(filepath.Join(t.TempDir(), "owner")), testHost)
	require.NoError(t, err)

	sock := filepath.Join(t.TempDir(), "s")

	ln, err := ListenOpener(sock)
	require.NoError(t, err)

	go func() { _ = s.ServeOpener(ln) }()

	t.Cleanup(func() { _ = ln.Close() })

	info, err := os.Stat(sock)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	path, err := RequestLoginPath(sock)
	require.NoError(t, err)

	p := &testPanel{t: t, s: s}
	assert.Equal(t, http.StatusSeeOther, p.do(httptestGet(t, path)).Code)
}

// A login path left unused expires.
func TestLoginPath_Expires(t *testing.T) {
	t.Parallel()
	s, path, err := New(ownerdir.Open(filepath.Join(t.TempDir(), "owner")), testHost)
	require.NoError(t, err)

	s.mu.Lock()
	for token := range s.tokens {
		s.tokens[token] = time.Now().Add(-time.Second)
	}
	s.mu.Unlock()

	p := &testPanel{t: t, s: s}
	assert.Equal(t, http.StatusUnauthorized, p.do(httptestGet(t, path)).Code)
}
