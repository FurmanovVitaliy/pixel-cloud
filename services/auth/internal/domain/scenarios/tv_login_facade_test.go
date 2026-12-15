package scenarios_test

import (
	"context"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
)

// Errors of a TV sign-in, named here for the transport.
var (
	ErrTvLoginNotFound = tvlogin.ErrNotFound
	ErrTvLoginClaimed  = tvlogin.ErrClaimed
	ErrTvLoginKey      = tvlogin.ErrKey
)

// StartTvLogin opens a code the TV shows (tvlogin.Service.Start).
func (a *AuthService) StartTvLogin(ctx context.Context, appID int32, publicKey, clientIP string) (userCode, deviceCode string, expiresAt time.Time, err error) {
	return a.tv.Start(ctx, appID, publicKey, clientIP)
}

// GetTvLogin is the public half of a code (tvlogin.Service.Get).
func (a *AuthService) GetTvLogin(ctx context.Context, code string) (userCode, publicKey, status string, err error) {
	return a.tv.Get(ctx, code)
}

// ClaimTvLogin opens the TV's session for the phone's account (tvlogin.Service.Claim).
func (a *AuthService) ClaimTvLogin(ctx context.Context, accessToken, sessionID, code string) (tvSessionID, publicKey string, err error) {
	return a.tv.Claim(ctx, accessToken, sessionID, code)
}

// FinishTvLogin lets the poll hand the tokens over (tvlogin.Service.Finish).
func (a *AuthService) FinishTvLogin(ctx context.Context, accessToken, sessionID, code, deviceID string) error {
	return a.tv.Finish(ctx, accessToken, sessionID, code, deviceID)
}

// PollTvLogin is the TV's poll (tvlogin.Service.Poll).
func (a *AuthService) PollTvLogin(ctx context.Context, deviceCode string) (tvlogin.PollResult, error) {
	return a.tv.Poll(ctx, deviceCode)
}
