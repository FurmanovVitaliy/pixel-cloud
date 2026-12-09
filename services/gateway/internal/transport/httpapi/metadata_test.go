package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/gateway"
)

// What a gRPC service behind the router reads of a request: grpc-gateway turns some of the
// client's headers into the call's metadata.
func metadataOf(t *testing.T, mux *runtime.ServeMux, header http.Header) metadata.MD {
	t.Helper()

	var md metadata.MD

	require.NoError(t, mux.HandlePath(http.MethodPost, "/probe", func(w http.ResponseWriter, r *http.Request, _ map[string]string) {
		ctx, err := runtime.AnnotateContext(r.Context(), mux, r, "/test.Probe/Probe")
		require.NoError(t, err)

		md, _ = metadata.FromOutgoingContext(ctx)
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/probe", http.NoBody)
	req.RemoteAddr = "203.0.113.7:51000"
	req.Header = header

	mux.ServeHTTP(httptest.NewRecorder(), req)

	return md
}

// A client names no metadata of the calls through Grpc-Metadata-* headers: neither the address,
// cookies and user agent the services trust, nor any other key a service may read one day.
func TestGatewayMux_ClientCannotWriteTheMetadataTheServicesTrust(t *testing.T) {
	t.Parallel()

	md := metadataOf(t, newGatewayMux(), http.Header{
		"Grpc-Metadata-X-Forwarded-For":        {"198.51.100.8"},
		"Grpc-Metadata-Grpcgateway-Cookie":     {"access_token=forged"},
		"Grpc-Metadata-Grpcgateway-User-Agent": {"forged"},
		// Go leaves a header name with "_" as it came: the key reaches gRPC in lower case.
		"Grpc-Metadata-role_level": {"admin"},
		"Cookie":                   {"access_token=real"},
		"User-Agent":               {"real"},
	})

	parsed := gateway.ParseGatewayMetadata(md)
	assert.Equal(t, "203.0.113.7", parsed.ForwardedFor)
	assert.Equal(t, "real", parsed.GatewayCookies["access_token"])
	assert.Equal(t, "real", parsed.UserAgent)
	// grpc-gateway's LegacyHeaderMatcher would pass this one on.
	assert.Empty(t, md.Get("role_level"), "a client named metadata of the call")
}
