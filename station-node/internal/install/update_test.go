package install

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const newImage = "registry.local/pixel-cloud/session@sha256:1111111111111111111111111111111111111111111111111111111111111111"

// installed lays out an installed station under a dry-run root, its owner key the given one.
func installed(t *testing.T, owner ed25519.PublicKey, site string) *Host {
	t.Helper()

	var out bytes.Buffer

	host := &Host{Root: t.TempDir(), DryRun: true, In: bufio.NewReader(strings.NewReader("")), Out: &out}
	require.NoError(t, os.MkdirAll(filepath.Join(host.Root, etcDir), 0o755))
	require.NoError(t, host.writeFile(ownerPubPath, []byte(base64.StdEncoding.EncodeToString(owner)+"\n"), 0o644))
	require.NoError(t, host.writeFile(configPath, []byte("session:\n  image: \""+testImage+"\"\n"), 0o644))
	require.NoError(t, host.writeFile(caPath, []byte("ca"), 0o644))

	st, err := json.Marshal(state{Name: "alice-pc", Image: testImage, Site: site})
	require.NoError(t, err)
	require.NoError(t, host.writeFile(statePath, st, 0o644))

	return host
}

func signed(t *testing.T, key ed25519.PrivateKey, data []byte) string {
	t.Helper()

	sum := sha256.Sum256(data)

	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, trust.FileMessage(sum[:]))) + "\n"
}

// self-update takes the site's image and a binary only with the owner's signature.
func TestSelfUpdate(t *testing.T) { //nolint:paralleltest // the site changes between the steps
	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	files := map[string]string{siteImage: testImage + "\n"}
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}

		_, _ = w.Write([]byte(data))
	}))
	t.Cleanup(site.Close)

	binary := []byte("new station")
	files[siteBinary] = string(binary)
	files[siteBinary+".sig"] = signed(t, private, binary)

	host := installed(t, public, site.URL)
	host.client = site.Client()
	require.NoError(t, host.writeFile(binaryPath+".sig", []byte(files[siteBinary+".sig"]), 0o644))

	// Nothing new: nothing happens.
	require.NoError(t, SelfUpdate(host, nil))
	assert.Empty(t, host.Out.(*bytes.Buffer).String())

	// A new image signed by another key is refused: the VPS could name a hostile image.
	_, imageStranger, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	files[siteImage] = newImage + "\n"
	files[siteImage+".sig"] = signed(t, imageStranger, []byte(newImage+"\n"))
	require.ErrorContains(t, SelfUpdate(host, nil), "session image")

	st, err := host.readState()
	require.NoError(t, err)
	assert.Equal(t, testImage, st.Image, "a wrongly-signed image is not taken")

	// The owner's new image goes into the config and the state.
	files[siteImage+".sig"] = signed(t, private, []byte(newImage+"\n"))

	require.NoError(t, SelfUpdate(host, nil))

	st, err = host.readState()
	require.NoError(t, err)
	assert.Equal(t, newImage, st.Image)

	config, err := os.ReadFile(host.path(configPath))
	require.NoError(t, err)
	assert.Contains(t, string(config), newImage)

	// A binary signed by another key is refused.
	_, stranger, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	files[siteBinary] = "evil station"
	files[siteBinary+".sig"] = signed(t, stranger, []byte(files[siteBinary]))
	require.ErrorContains(t, SelfUpdate(host, nil), "not the owner's")

	// The owner's new binary installs itself.
	files[siteBinary] = "newer station"
	files[siteBinary+".sig"] = signed(t, private, []byte(files[siteBinary]))
	require.NoError(t, SelfUpdate(host, nil))
	assert.Contains(t, host.Out.(*bytes.Buffer).String(), "update")
}

// After a new session image the station drops the ones it no longer runs: they pile up by
// gigabytes with each update.
func TestOldImages(t *testing.T) {
	t.Parallel()

	const repo = "192.0.2.1:5000/pixel-cloud/session"

	pinned := repo + "@sha256:aaaa"
	listing := strings.Join([]string{
		pinned + " 847b0e51dfa0",
		repo + "@sha256:bbbb 0903361fcd81",
		repo + "@sha256:bbbb 0903361fcd81",
		repo + "@<none> 1111aaaa2222",
		repo + "@sha256:cccc c9b6b94c601f",
		repo + "@sha256:dddd 847b0e51dfa0",
		"",
	}, "\n")

	assert.Equal(t, []string{repo + "@sha256:bbbb", repo + "@sha256:cccc"}, oldImages(listing, pinned))
	assert.Empty(t, oldImages(pinned+" 847b0e51dfa0\n", pinned))
	assert.Empty(t, oldImages("", pinned))
}
