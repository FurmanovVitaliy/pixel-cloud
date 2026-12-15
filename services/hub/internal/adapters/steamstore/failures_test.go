package steamstore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An answer that is not 200 or not JSON, a store that does not answer and an address that is not
// one are errors, not "no such game".
func TestDescribeApp_Failures(t *testing.T) {
	t.Parallel()

	for name, handler := range map[string]http.HandlerFunc{
		"500":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"not json": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) },
	} {
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)

		_, _, err := NewCatalog(server.URL, "english", time.Second).DescribeApp(context.Background(), 1)
		require.Error(t, err, name)
	}

	_, _, err := NewCatalog("http://127.0.0.1:1", "english", 100*time.Millisecond).DescribeApp(context.Background(), 1)
	require.Error(t, err)

	_, _, err = NewCatalog("http://bad\x7f", "english", time.Second).DescribeApp(context.Background(), 1)
	require.Error(t, err)
}

// A cover address that is not one keeps the plain path.
func TestPortraitCover_BadAddress(t *testing.T) {
	t.Parallel()

	c := NewCatalog("http://store", "english", time.Second)
	c.coverBaseURL = "http://bad\x7f"
	assert.Equal(t, "http://bad\x7f/steam/apps/1/library_600x900.jpg", c.portraitCover(context.Background(), 1))
}
