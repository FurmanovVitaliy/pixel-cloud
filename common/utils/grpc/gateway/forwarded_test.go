package gateway

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/metadata"
)

// grpc-gateway appends each hop's peer; the client's address is the first.
func TestParseGatewayMetadata_FirstForwardedAddress(t *testing.T) {
	t.Parallel()

	md := metadata.Pairs("x-forwarded-for", "198.51.100.7, 127.0.0.1")
	assert.Equal(t, "198.51.100.7", ParseGatewayMetadata(md).ForwardedFor)

	md = metadata.Pairs("x-forwarded-for", "203.0.113.9")
	assert.Equal(t, "203.0.113.9", ParseGatewayMetadata(md).ForwardedFor)
}
