package geo_test

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/geo"
)

func TestOpen_MissingFileIsAnError(t *testing.T) {
	t.Parallel()
	_, err := geo.Open(filepath.Join(t.TempDir(), "no-such-file.mmdb"))
	assert.Error(t, err)
}

func TestOpen_NotAMMDBIsAnError(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "garbage.mmdb")
	require.NoError(t, os.WriteFile(path, []byte("this is not a maxmind db"), 0o644))

	_, err := geo.Open(path)
	assert.Error(t, err)
}

// A nil *Cities knows no place: every lookup comes back empty, whatever the address.
func TestPlace_NilCitiesKnowsNoPlace(t *testing.T) {
	t.Parallel()

	var c *geo.Cities

	for _, ip := range []string{"203.0.113.7", "2001:db8::1", "not-an-ip"} {
		city, country := c.Place(ip)
		assert.Empty(t, city, "ip %q", ip)
		assert.Empty(t, country, "ip %q", ip)
	}
}

func TestClose_NilCitiesIsANoOp(t *testing.T) {
	t.Parallel()

	var c *geo.Cities
	require.NoError(t, c.Close())
}

// Real lookups need a GeoLite2-City file; it is local data, not a download. Without the
// variable the test is skipped, like the Postgres/Redis integration tests.
func TestPlace_WithDatabase(t *testing.T) {
	t.Parallel()

	path := os.Getenv("AUTH_TEST_GEOIP_MMDB")
	if path == "" {
		t.Skip("AUTH_TEST_GEOIP_MMDB is not set")
	}

	c, err := geo.Open(path)

	require.NoError(t, err)
	defer func() {
		assert.NoError(t, c.Close())
	}()

	for _, tc := range []struct {
		ip          string
		wantCity    string
		wantCountry string
	}{
		// A well-known public resolver address: a public address with a known country.
		{"8.8.8.8", "", "United States"},
		// Private, loopback and link-local addresses carry no place even with a database.
		{"127.0.0.1", "", ""},
		{"::1", "", ""},
		{"10.0.0.1", "", ""},
		{"fd00::1", "", ""},
		{"169.254.1.1", "", ""},
		// Unparseable input never reaches the database.
		{"not-an-ip", "", ""},
	} {
		city, country := c.Place(tc.ip)
		assert.Equal(t, tc.wantCity, city, "ip %q", tc.ip)
		assert.Equal(t, tc.wantCountry, country, "ip %q", tc.ip)
	}
}

// writeDatabase writes a GeoIP database of two records: 203.0.113.0/24 in Exampleville,
// Exampleland, and 198.51.100.0/24 with a country only.
func writeDatabase(t *testing.T) string {
	t.Helper()

	tree, err := mmdbwriter.New(mmdbwriter.Options{DatabaseType: "GeoLite2-City", RecordSize: 24, IncludeReservedNetworks: true})
	require.NoError(t, err)

	names := func(en string) mmdbtype.Map {
		return mmdbtype.Map{"names": mmdbtype.Map{"en": mmdbtype.String(en)}}
	}

	_, city, err := net.ParseCIDR("203.0.113.0/24")
	require.NoError(t, err)
	require.NoError(t, tree.Insert(city, mmdbtype.Map{"city": names("Exampleville"), "country": names("Exampleland")}))

	_, country, err := net.ParseCIDR("198.51.100.0/24")
	require.NoError(t, err)
	require.NoError(t, tree.Insert(country, mmdbtype.Map{"country": names("Exampleland")}))

	path := filepath.Join(t.TempDir(), "cities.mmdb")
	f, err := os.Create(path)
	require.NoError(t, err)

	_, err = tree.WriteTo(f)
	require.NoError(t, err)
	require.NoError(t, f.Close())

	return path
}

// A public address gets its city and country, or its country alone; an address the database does
// not hold, a private one and anything not an address get nothing.
func TestPlace_WrittenDatabase(t *testing.T) {
	t.Parallel()

	c, err := geo.Open(writeDatabase(t))
	require.NoError(t, err)

	for ip, want := range map[string][2]string{
		"203.0.113.7":  {"Exampleville", "Exampleland"},
		"198.51.100.1": {"", "Exampleland"},
		"192.0.2.1":    {"", ""},
		"10.0.0.1":     {"", ""},
		"not-an-ip":    {"", ""},
	} {
		city, country := c.Place(ip)
		assert.Equal(t, want, [2]string{city, country}, ip)
	}

	require.NoError(t, c.Close())

	city, _ := c.Place("203.0.113.7")
	assert.Empty(t, city, "a closed database answers nothing")
}
