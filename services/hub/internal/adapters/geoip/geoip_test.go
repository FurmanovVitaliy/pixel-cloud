package geoip

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A public address gets a place; private, loopback and garbage addresses do not. The GeoLite2
// database is licensed and not in the repository: without HUB_TEST_GEOIP_MMDB naming a copy, the
// test is skipped, like auth's TestPlace_WithDatabase.
func TestLocate(t *testing.T) {
	t.Parallel()

	path := os.Getenv("HUB_TEST_GEOIP_MMDB")
	if path == "" {
		t.Skip("HUB_TEST_GEOIP_MMDB is not set")
	}

	l, err := Open(path)
	require.NoError(t, err)

	defer l.Close()

	lat, lon, ok := l.Locate("8.8.8.8")
	assert.True(t, ok)
	assert.NotZero(t, lat)
	assert.NotZero(t, lon)

	for _, ip := range []string{"127.0.0.1", "172.16.0.7", "172.16.0.8", "fe80::1", "not-an-ip"} {
		_, _, located := l.Locate(ip)
		assert.False(t, located, ip)
	}
}

// A missing database knows nothing and does not fail.
func TestLocate_WithoutDatabase(t *testing.T) {
	t.Parallel()

	var none *Locator

	_, _, ok := none.Locate("8.8.8.8")
	assert.False(t, ok)
}

// writeDatabase writes a GeoIP database of two records: 203.0.113.0/24 at a place, and
// 198.51.100.0/24 with a country but no coordinates.
func writeDatabase(t *testing.T) string {
	t.Helper()

	tree, err := mmdbwriter.New(mmdbwriter.Options{DatabaseType: "GeoLite2-City", RecordSize: 24, IncludeReservedNetworks: true})
	require.NoError(t, err)

	_, placed, err := net.ParseCIDR("203.0.113.0/24")
	require.NoError(t, err)
	require.NoError(t, tree.Insert(placed, mmdbtype.Map{"location": mmdbtype.Map{
		"latitude": mmdbtype.Float64(50.11), "longitude": mmdbtype.Float64(8.68),
	}}))

	_, nowhere, err := net.ParseCIDR("198.51.100.0/24")
	require.NoError(t, err)
	require.NoError(t, tree.Insert(nowhere, mmdbtype.Map{"country": mmdbtype.Map{"iso_code": mmdbtype.String("DE")}}))

	path := filepath.Join(t.TempDir(), "cities.mmdb")
	f, err := os.Create(path)
	require.NoError(t, err)

	_, err = tree.WriteTo(f)
	require.NoError(t, err)
	require.NoError(t, f.Close())

	return path
}

// An address of the database gets its place; one it does not hold, one without coordinates, a
// private one and anything not an address get none.
func TestLocate_WrittenDatabase(t *testing.T) {
	t.Parallel()

	l, err := Open(writeDatabase(t))
	require.NoError(t, err)

	lat, lon, ok := l.Locate("203.0.113.7")
	assert.True(t, ok)
	assert.InDelta(t, 50.11, lat, 1e-6)
	assert.InDelta(t, 8.68, lon, 1e-6)

	for _, ip := range []string{"198.51.100.1", "192.0.2.1", "10.0.0.1", "not-an-ip"} {
		_, _, located := l.Locate(ip)
		assert.False(t, located, ip)
	}

	require.NoError(t, l.Close())
}

// A file that is not there or not a database is an error; closing no database is nothing.
func TestOpen_Refuses(t *testing.T) {
	t.Parallel()

	_, err := Open(filepath.Join(t.TempDir(), "missing.mmdb"))
	require.Error(t, err)

	garbage := filepath.Join(t.TempDir(), "garbage.mmdb")
	require.NoError(t, os.WriteFile(garbage, []byte("not a database"), 0o600))
	_, err = Open(garbage)
	require.Error(t, err)

	var none *Locator
	require.NoError(t, none.Close())
}
