package link

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The place the owner wrote wins: nothing is asked of anyone.
func TestLocate_Fixed(t *testing.T) {
	t.Parallel()

	fixed := Location{City: "Berlin", Lat: 52.5, Lon: 13.4}
	place, err := Locator{Fixed: fixed, LookupURL: "https://unused.example"}.Locate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, fixed, place)
}

// Without a place and a lookup service, the place is unknown and no request leaves the station.
func TestLocate_Unknown(t *testing.T) {
	t.Parallel()

	place, err := Locator{}.Locate(t.Context())
	require.NoError(t, err)
	assert.False(t, place.Known())
}

// A lookup service answers as ip-api does; only HTTPS is asked.
func TestLocate_Lookup(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"country":"Germany","regionName":"Berlin","region":"BE","city":"Berlin","lat":52.5,"lon":13.4,"timezone":"Europe/Berlin"}`))
	}))
	t.Cleanup(srv.Close)

	place, err := Locator{LookupURL: srv.URL, Client: srv.Client()}.Locate(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Location{Country: "Germany", Region: "Berlin", City: "Berlin", Lat: 52.5, Lon: 13.4, Timezone: "Europe/Berlin"}, place)

	_, err = Locator{LookupURL: "http://ip-api.com/json/"}.Locate(t.Context())
	require.ErrorContains(t, err, "only over https")
}

// A lookup that fails says why.
func TestLocate_LookupFails(t *testing.T) {
	t.Parallel()

	for name, handler := range map[string]http.HandlerFunc{
		"status":   func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		"not JSON": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) },
	} {
		srv := httptest.NewTLSServer(handler)
		t.Cleanup(srv.Close)

		_, err := Locator{LookupURL: srv.URL, Client: srv.Client()}.Locate(t.Context())
		require.Error(t, err, name)
	}

	_, err := Locator{LookupURL: "https://127.0.0.1:1"}.Locate(t.Context())
	require.Error(t, err, "unreachable")
}
