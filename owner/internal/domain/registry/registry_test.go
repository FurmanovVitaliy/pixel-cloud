package registry

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testImage = "registry.local/pixel-cloud/session@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestCheckInit(t *testing.T) {
	t.Parallel()

	good := InitParams{Endpoint: "198.51.100.1:51820", ServerKey: "AAAA", Network: "10.0.0.1/24", HubPort: 44046, Image: testImage}
	prefix, err := CheckInit(good)
	require.NoError(t, err)
	assert.Equal(t, "10.0.0.1/24", prefix.String())

	for _, mutate := range []func(*InitParams){
		func(p *InitParams) { p.Endpoint = "bad" },
		func(p *InitParams) { p.ServerKey = "" },
		func(p *InitParams) { p.Network = "bad" },
		func(p *InitParams) { p.Image = "latest" },
	} {
		p := good
		mutate(&p)
		_, err := CheckInit(p)
		require.Error(t, err)
	}
}

func TestRegistryAddressesAndStations(t *testing.T) {
	t.Parallel()

	reg := Registry{Network: "10.0.0.1/29", Retired: []string{"10.0.0.2"}}
	ownerAddr, err := reg.OwnerAddress()
	require.NoError(t, err)
	assert.Equal(t, "10.0.0.6", ownerAddr.String())

	_, err = (Registry{Network: "bad"}).OwnerAddress()
	require.Error(t, err)
	_, err = (Registry{Network: "10.0.0.0/31"}).OwnerAddress()
	require.Error(t, err)
	_, err = (Registry{Network: "bad"}).NextAddress()
	require.Error(t, err)
	_, err = (Registry{Network: "10.0.0.0/31"}).NextAddress()
	require.Error(t, err)

	genKey := func() string {
		k, kErr := ecdh.X25519().GenerateKey(rand.Reader)
		require.NoError(t, kErr)

		return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
	}

	wg1 := genKey()
	wg2 := genKey()
	wg3 := genKey()
	wg4 := genKey()

	addr, added, err := reg.AdmitStation("s1", wg1, time.Unix(0, 0))
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, "10.0.0.3", addr.String())

	// Idempotent admit for same key
	addr2, added, err := reg.AdmitStation("s1", wg1, time.Unix(0, 0))
	require.NoError(t, err)
	assert.False(t, added)
	assert.Equal(t, addr, addr2)

	// Duplicate name or invalid inputs
	_, _, err = reg.AdmitStation("s1", wg2, time.Unix(0, 0))
	require.Error(t, err)
	_, _, err = reg.AdmitStation("BAD NAME", wg2, time.Unix(0, 0))
	require.Error(t, err)
	_, _, err = reg.AdmitStation("s2", "short", time.Unix(0, 0))
	require.Error(t, err)

	// Revoke, Forget, and exhaust remaining addresses (.4, .5)
	require.Error(t, reg.Revoke("missing"))
	require.Error(t, reg.Forget("s1"))
	require.NoError(t, reg.Revoke("s1"))
	_, _, err = reg.AdmitStation("s1", wg1, time.Unix(0, 0))
	require.Error(t, err)
	require.NoError(t, reg.Forget("s1"))

	_, _, err = reg.AdmitStation("s2", wg2, time.Unix(0, 0))
	require.NoError(t, err)
	_, _, err = reg.AdmitStation("s3", wg3, time.Unix(0, 0))
	require.NoError(t, err)
	_, _, err = reg.AdmitStation("s4", wg4, time.Unix(0, 0))
	require.Error(t, err)
}

func TestSettingsCheck(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "deploy", "vps", "owner"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "deploy", "vps", "owner", "publish.sh"), nil, 0o600))

	good := DefaultSettings()
	good.VPS = "root@192.0.2.1"
	good.Repo = repo
	good.Site = "https://example.com"
	good.Restic = "/backups"
	good.HubAdmin = "127.0.0.1:44048"
	good.AuthAdmin = "127.0.0.1:44049"
	good.BackupKey = "/k/key"
	require.NoError(t, good.Check())
	assert.True(t, ValidSSHDestination("root@192.0.2.1"))

	for _, mutate := range []func(*Settings){
		func(s *Settings) { s.VPS = "bad" },
		func(s *Settings) { s.Repo = "relative" },
		func(s *Settings) { s.Repo = t.TempDir() },
		func(s *Settings) { s.Site = "http://example.com" },
		func(s *Settings) { s.Restic = "-r" },
		func(s *Settings) { s.HubAdmin = "10.0.0.1:1" },
		func(s *Settings) { s.AuthAdmin = "10.0.0.1:1" },
		func(s *Settings) { s.BackupKey = "rel" },
		func(s *Settings) { s.KeepDaily = -1 },
		func(s *Settings) { s.KeepDaily, s.KeepWeekly, s.KeepMonthly = 0, 0, 0 },
	} {
		s := good
		mutate(&s)
		require.Error(t, s.Check())
	}
}
