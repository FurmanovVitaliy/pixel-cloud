package grpcapi

import (
	"context"

	"github.com/google/uuid"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/gateway"
)

// extractSessionID: a browser's request through the gateway names its login only by the
// session_id cookie, never by the body; without the cookie nobody is logged in.
func extractSessionID(ctx context.Context, req *sso.LogoutRequest) (string, error) {
	metadata, isGateway := gateway.IsGatewayRequest(ctx)
	if isGateway {
		sessionID := gateway.ParseGatewayMetadata(metadata).GatewayCookies["session_id"]
		if !validSessionCookie(sessionID) {
			return "", ErrInvalidToken
		}

		return sessionID, nil
	}

	// if not gateway request, then it is a gRPC request
	if err := validateProtoRequest(req); err != nil {
		return "", ErrValidationFailed
	}

	sessionID := req.GetSessionId()

	return sessionID, nil
}

func extractRefreshToken(ctx context.Context, req *sso.RefreshTokenRequest) (string, error) {
	metadata, isGateway := gateway.IsGatewayRequest(ctx)
	if isGateway {
		md := gateway.ParseGatewayMetadata(metadata)

		// No cookie: nobody is logged in, which is not a malformed request.
		refreshToken := md.GatewayCookies["refresh_token"]
		if !validTokenCookie(refreshToken) {
			return "", ErrInvalidToken
		}

		return refreshToken, nil
	}
	// if not gateway request, then it is a gRPC request
	if err := validateProtoRequest(req); err != nil {
		return "", ErrValidationFailed
	}

	refreshToken := req.GetRefreshToken()

	return refreshToken, nil
}

func extractAccessToken(ctx context.Context, req any) (string, error) {
	metadata, isGateway := gateway.IsGatewayRequest(ctx)
	if isGateway {
		md := gateway.ParseGatewayMetadata(metadata)

		// No cookie: nobody is logged in, which is not a malformed request.
		accessToken := md.GatewayCookies["access_token"]
		if !validTokenCookie(accessToken) {
			return "", ErrInvalidToken
		}

		return accessToken, nil
	}

	switch r := req.(type) {
	case interface{ GetAccessToken() string }:
		if err := validateProtoRequest(r); err != nil {
			return "", ErrValidationFailed
		}

		accessToken := r.GetAccessToken()

		return accessToken, nil
	default:
		return "", ErrValidationFailed.WithFields(apperror.ErrorFields{
			"cause": "request does not implement GetAccessToken",
		})
	}
}

func extractUserAgent(ctx context.Context) string {
	metadata, isGateway := gateway.IsGatewayRequest(ctx)
	if isGateway {
		md := gateway.ParseGatewayMetadata(metadata)
		return md.UserAgent
	}

	return "unknown"
}

func extractClientIP(ctx context.Context) string {
	metadata, isGateway := gateway.IsGatewayRequest(ctx)
	if isGateway {
		md := gateway.ParseGatewayMetadata(metadata)
		return md.ForwardedFor
	}

	return "unknown"
}

func validateProtoRequest(req any) error {
	if v, ok := req.(interface{ Validate() error }); ok {
		return v.Validate()
	}

	return nil
}

// maxTokenLen bounds a token from a cookie: ours are a few hundred bytes, and anything larger is
// not parsed at all.
const maxTokenLen = 4096

// validTokenCookie: a token cookie that is there and not oversized. Its signature is checked later.
func validTokenCookie(token string) bool {
	return token != "" && len(token) <= maxTokenLen
}

// validSessionCookie: a session id cookie in the form auth gives them, a UUID; nothing else
// reaches a Redis key.
func validSessionCookie(id string) bool {
	return uuid.Validate(id) == nil
}
