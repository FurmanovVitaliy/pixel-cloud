package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/metadata"
)

// The hub reads the player's cookies the way grpc-gateway passes them for POST /play.
func TestSignalingContext_ForwardsCookies(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/play", http.NoBody)
	r.Header.Set("Cookie", "access_token=a; session_id=s")
	r.Header.Set("User-Agent", "test-browser")

	md, ok := metadata.FromOutgoingContext(signalingContext(context.Background(), r))

	assert.True(t, ok)
	assert.Equal(t, []string{"access_token=a; session_id=s"}, md.Get("grpcgateway-cookie"))
	assert.Equal(t, []string{"test-browser"}, md.Get("grpcgateway-user-agent"))
}

func TestSignalingContext_WithoutCookies(t *testing.T) {
	t.Parallel()

	md, _ := metadata.FromOutgoingContext(signalingContext(context.Background(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/play", http.NoBody)))

	assert.Empty(t, md.Get("grpcgateway-cookie"))
}
