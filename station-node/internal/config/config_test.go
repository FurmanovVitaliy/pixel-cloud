package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validConfig() Config {
	c := Default()

	c.Env = "local"
	c.HubClient.Target = "hub:443"
	c.ScannerSearch.TargetExtensions = []string{".x86_64"}
	c.ScannerSearch.Catalogs = []string{"/games"}
	c.Session.Video.Profile = "main"

	return c
}

// parse reads a YAML text as Load does, without validating it.
func parse(t *testing.T, text string) Config {
	t.Helper()

	c, _, err := decode([]byte(text))
	require.NoError(t, err)

	return c
}

// The stem of the station's containers' names: a second station on the same docker (the stream
// bench) has its own, and a name the station makes must still read as one.
func TestValidate_ContainerPrefix(t *testing.T) {
	t.Parallel()

	for prefix, ok := range map[string]bool{
		"pixel-cloud-":       true,
		"pixel-cloud-bench-": true,
		"":                   false,
		"pixel-cloud":        false,
		"Pixel-Cloud-":       false,
		"pixel cloud-":       false,
	} {
		c := validConfig()
		c.Session.ContainerPrefix = prefix

		if ok {
			assert.NoError(t, c.Validate(), prefix)
		} else {
			assert.Error(t, c.Validate(), prefix)
		}
	}
}

func TestContainerPrefix_DefaultsToPixelCloud(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "pixel-cloud-", parse(t, "session:\n  max_sessions: 0\n").Session.ContainerPrefix)
}

func TestFEC_ZeroFromTheFileTurnsItOff(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		yaml          string
		media, repair uint32
	}{
		{"session:\n  video:\n    gop: 1\n", 10, 1},
		{"session:\n  video:\n    fec_repair: 0\n", 10, 0},
		{"session:\n  video:\n    fec_media: 0\n    fec_repair: 0\n", 0, 0},
		{"session:\n  video:\n    fec_media: 5\n    fec_repair: 2\n", 5, 2},
	} {
		media, repair := parse(t, tc.yaml).Session.Video.FEC()
		assert.Equal(t, tc.media, media, tc.yaml)
		assert.Equal(t, tc.repair, repair, tc.yaml)
	}
}

// The station's place: coordinates on the globe, and a lookup service only over HTTPS.
func TestValidate_Location(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		loc locationConfig
		ok  bool
	}{
		"unknown":          {locationConfig{}, true},
		"written":          {locationConfig{City: "Berlin", Lat: 52.5, Lon: 13.4}, true},
		"looked up":        {locationConfig{LookupURL: "https://geo.example/json"}, true},
		"lookup over http": {locationConfig{LookupURL: "http://ip-api.com/json/"}, false},
		"off the globe":    {locationConfig{Lat: 91}, false},
		"lon off":          {locationConfig{Lon: -181}, false},
	} {
		cfg := validConfig()
		cfg.Location = c.loc

		if c.ok {
			assert.NoError(t, cfg.Validate(), name)
		} else {
			assert.Error(t, cfg.Validate(), name)
		}
	}
}

// A key the station does not know is refused: a typo must not leave a setting at its default.
// The keys of retired features are passed over and named, for configs installed before.
func TestDecode_UnknownAndRetiredKeys(t *testing.T) {
	t.Parallel()

	_, _, err := decode([]byte("session:\n  max_sesions: 2\n"))
	require.ErrorContains(t, err, "max_sesions")

	c, passed, err := decode([]byte("app:\n  name: station-node\nscripts_runner:\n  enabled: false\n" +
		"igbd:\n  id: x\nscanner_enricher:\n  max_retries: 3\n" +
		"scanner:\n  enable_igdb_enricher: false\n  parallel_workers: 2\nmonitoring:\n  enable_custom: true\n"))
	require.NoError(t, err)
	assert.Equal(t, []string{"app", "scripts_runner", "igbd", "scanner_enricher", "scanner.enable_igdb_enricher", "monitoring.enable_custom"}, passed)
	assert.Equal(t, 2, c.Scanner.ParallelWorkers, "the rest of the group is read")

	_, passed, err = decode(nil)
	require.NoError(t, err)
	assert.Empty(t, passed)
}

// What the file says replaces the default, a zero or false too; what it leaves out keeps it.
func TestDecode_TheFileOverDefault(t *testing.T) {
	t.Parallel()

	c := parse(t, "session:\n  ice_port_guesses: 0\n  video:\n    h265: false\n    station_bitrate: 0\n")
	assert.Equal(t, 0, c.Session.ICEPortGuesses)
	assert.False(t, c.Session.Video.H265)
	assert.Equal(t, 0, c.Session.Video.StationBitrate)
	assert.True(t, c.Session.Video.AV1)
	assert.Equal(t, 1920, c.Session.Video.Width)
	assert.Equal(t, []string{"1.1.1.1", "9.9.9.9"}, c.Session.Steam.DNS)
}

// Validate names every problem at once.
func TestValidate_EveryProblemAtOnce(t *testing.T) {
	t.Parallel()

	c := Default()
	c.Logger.Level = "loud"
	c.Session.MaxSessions = -1

	err := c.Validate()
	for _, want := range []string{
		"logger.level", "hub_client.target", "scanner_search.target_extensions",
		"scanner_search.catalogs", "session.max_sessions", "hub_client.secure is off",
	} {
		assert.ErrorContains(t, err, want)
	}
}

// Load reads a file and validates it; a file it cannot read or parse is an error naming it.
func TestLoad(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	require.NoError(t, os.WriteFile(good, []byte("environment: local\nhub_client:\n  target: hub:443\n"+
		"scanner_search:\n  catalogs: [/games]\n  target_extensions: [.exe]\nigbd:\n  id: x\n"), 0o600))

	c, passed, err := Load(good)
	require.NoError(t, err)
	assert.Equal(t, "hub:443", c.HubClient.Target)
	assert.Equal(t, []string{"igbd"}, passed)

	_, _, err = Load(filepath.Join(dir, "none.yaml"))
	require.ErrorContains(t, err, "read config")

	bad := filepath.Join(dir, "bad.yaml")
	require.NoError(t, os.WriteFile(bad, []byte("session: [\n"), 0o600))

	_, _, err = Load(bad)
	require.ErrorContains(t, err, bad)

	invalid := filepath.Join(dir, "invalid.yaml")
	require.NoError(t, os.WriteFile(invalid, []byte("environment: local\n"), 0o600))

	_, _, err = Load(invalid)
	require.ErrorContains(t, err, "hub_client.target")
}
