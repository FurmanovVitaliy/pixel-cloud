package grpcapi

import (
	"context"
	"strings"
	"testing"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"google.golang.org/grpc/metadata"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gatewayCtx builds the incoming context of a request that came through grpc-gateway.
func gatewayCtx(t *testing.T, pairs ...string) context.Context {
	t.Helper()
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs(pairs...))
}

func TestExtractSessionID_GatewayCookieWinsOverRequest(t *testing.T) {
	t.Parallel()
	ctx := gatewayCtx(t, "grpcgateway-user-agent", "ua", "grpcgateway-cookie", "session_id=1b84c27f-0a1e-4c9b-b2d3-4e5f6a7b8c9d")
	req := &sso.LogoutRequest{SessionId: "from-request"}

	id, err := extractSessionID(ctx, req)
	require.NoError(t, err)
	assert.Equal(t, "1b84c27f-0a1e-4c9b-b2d3-4e5f6a7b8c9d", id)
}

func TestExtractSessionID_GatewayIgnoresTheRequest(t *testing.T) {
	t.Parallel()
	ctx := gatewayCtx(t, "grpcgateway-user-agent", "ua", "grpcgateway-cookie", "access_token=t")
	// A browser names its login by the cookie only: a session id in the body is not its own.
	req := &sso.LogoutRequest{SessionId: "0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c"}

	_, err := extractSessionID(ctx, req)
	assert.ErrorIs(t, err, ErrInvalidToken, "got %v", err)
}

func TestExtractSessionID_NoCookieIsNotLoggedIn(t *testing.T) {
	t.Parallel()
	ctx := gatewayCtx(t, "grpcgateway-user-agent", "ua")

	_, err := extractSessionID(ctx, &sso.LogoutRequest{})
	assert.ErrorIs(t, err, ErrInvalidToken, "got %v", err)
}

func TestExtractSessionID_DirectGRPCReadsTheRequest(t *testing.T) {
	t.Parallel()

	id, err := extractSessionID(context.Background(), &sso.LogoutRequest{SessionId: "0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c"})
	require.NoError(t, err)
	assert.Equal(t, "0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c", id)
}

func TestExtractRefreshToken_GatewayCookieIsRequired(t *testing.T) {
	t.Parallel()
	ctx := gatewayCtx(t, "grpcgateway-user-agent", "ua", "grpcgateway-cookie", "refresh_token=rt")

	token, err := extractRefreshToken(ctx, &sso.RefreshTokenRequest{})
	require.NoError(t, err)
	assert.Equal(t, "rt", token)

	_, err = extractRefreshToken(gatewayCtx(t, "grpcgateway-user-agent", "ua"), &sso.RefreshTokenRequest{RefreshToken: "ignored"})
	assert.ErrorIs(t, err, ErrInvalidToken, "got %v", err)
}

func TestExtractRefreshToken_DirectGRPCReadsTheRequest(t *testing.T) {
	t.Parallel()

	token, err := extractRefreshToken(context.Background(), &sso.RefreshTokenRequest{RefreshToken: "direct"})
	require.NoError(t, err)
	assert.Equal(t, "direct", token)
}

func TestExtractAccessToken_GatewayCookieWins(t *testing.T) {
	t.Parallel()
	ctx := gatewayCtx(t, "grpcgateway-user-agent", "ua", "grpcgateway-cookie", "access_token=tok")

	token, err := extractAccessToken(ctx, &sso.VerifyAccessRequest{AccessToken: "ignored"})
	require.NoError(t, err)
	assert.Equal(t, "tok", token)

	_, err = extractAccessToken(gatewayCtx(t, "grpcgateway-user-agent", "ua"), &sso.VerifyAccessRequest{})
	assert.ErrorIs(t, err, ErrInvalidToken, "got %v", err)
}

func TestExtractAccessToken_DirectGRPCReadsTheRequest(t *testing.T) {
	t.Parallel()
	// VerifyAccessRequest requires both access_token and session_id per sso.proto.
	token, err := extractAccessToken(context.Background(), &sso.VerifyAccessRequest{AccessToken: "direct", SessionId: "0a73b16e-9f0d-4b8a-a1c2-3d4e5f6a7b8c"})
	require.NoError(t, err)
	assert.Equal(t, "direct", token)
}

func TestExtractAccessToken_NonTokenRequestIsRejected(t *testing.T) {
	t.Parallel()

	_, err := extractAccessToken(context.Background(), struct{}{})
	assert.ErrorIs(t, err, ErrValidationFailed, "got %v", err)
}

func TestExtractUserAgent(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "grpc-web-client", extractUserAgent(gatewayCtx(t, "grpcgateway-user-agent", "grpc-web-client")))
	assert.Equal(t, "unknown", extractUserAgent(context.Background()))
}

func TestExtractClientIP_FirstHopOfForwardedFor(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "203.0.113.4", extractClientIP(gatewayCtx(t, "grpcgateway-user-agent", "ua", "x-forwarded-for", "203.0.113.4, 198.51.100.8")))
	assert.Equal(t, "203.0.113.9", extractClientIP(gatewayCtx(t, "grpcgateway-user-agent", "ua", "x-forwarded-for", "203.0.113.9")))
	assert.Equal(t, "unknown", extractClientIP(context.Background()))
}

// A cookie that is not a session id auth gives, or a token far larger than any it gives, is no login:
// it reaches neither a Redis key nor the token parser.
func TestCookies_GarbageIsNotALogin(t *testing.T) {
	t.Parallel()

	for _, cookie := range []string{
		"session_id=*", "session_id=server_session:*", "session_id=../../x", "session_id=%0Ax",
		"access_token=" + strings.Repeat("a", maxTokenLen+1),
	} {
		ctx := gatewayCtx(t, "grpcgateway-user-agent", "ua", "grpcgateway-cookie", cookie)

		_, sessionErr := extractSessionID(ctx, &sso.LogoutRequest{})
		_, tokenErr := extractAccessToken(ctx, &sso.VerifyAccessRequest{})
		_, _, credentialsErr := cookieCredentials(ctx)

		for _, err := range []error{sessionErr, tokenErr, credentialsErr} {
			assert.ErrorIs(t, err, ErrInvalidToken, cookie)
		}
	}
}

// A refresh straight from another service names its token in the request, which must validate.
func TestExtractRefreshToken_OutsideTheGateway(t *testing.T) {
	t.Parallel()

	token, err := extractRefreshToken(context.Background(), &sso.RefreshTokenRequest{RefreshToken: "r"})
	require.NoError(t, err)
	assert.Equal(t, "r", token)

	_, err = extractRefreshToken(context.Background(), &sso.RefreshTokenRequest{RefreshToken: strings.Repeat("r", 5000)})
	require.ErrorIs(t, err, ErrValidationFailed)

	require.NoError(t, validateProtoRequest(struct{}{}), "a value without Validate passes")
}
