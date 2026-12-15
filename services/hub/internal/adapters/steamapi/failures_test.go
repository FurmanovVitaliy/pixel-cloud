package steamapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// An answer that is not 200 or not JSON, and an address that is not one, are errors, not an
// empty library.
func TestOwnedGames_Failures(t *testing.T) {
	t.Parallel()

	for name, handler := range map[string]http.HandlerFunc{
		"500":      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"not json": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) },
	} {
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)

		_, err := New(server.URL, "k", time.Second).OwnedGames(context.Background(), 1)
		require.Error(t, err, name)
	}

	_, err := New("http://bad\x7f", "k", time.Second).OwnedGames(context.Background(), 1)
	require.Error(t, err)
}
