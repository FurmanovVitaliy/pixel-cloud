package grpcapi

import (
	"context"
	"errors"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func tvError(err error) error {
	switch {
	case errors.Is(err, tvlogin.ErrNotFound):
		return ErrTvLoginNotFound
	case errors.Is(err, tvlogin.ErrClaimed):
		return ErrTvLoginClaimed
	case errors.Is(err, tvlogin.ErrKey):
		return ErrValidationFailed
	case errors.Is(err, account.ErrInvalidToken):
		return ErrInvalidToken
	case errors.Is(err, sessions.ErrSessionRevoked):
		return ErrSessionExpired
	case errors.Is(err, account.ErrUserBlocked):
		return ErrUserBlocked
	default:
		return internalOr(err)
	}
}

func (a *authAPI) StartTvLogin(ctx context.Context, req *sso.StartTvLoginRequest) (*sso.StartTvLoginResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	userCode, deviceCode, expiresAt, err := a.deps.TV.Start(ctx, req.GetAppId(), req.GetPublicKey(), extractClientIP(ctx))
	if err != nil {
		return nil, tvError(err)
	}

	return &sso.StartTvLoginResponse{
		UserCode: userCode, DeviceCode: deviceCode, ExpiresAt: timestamppb.New(expiresAt),
	}, nil
}

func (a *authAPI) GetTvLogin(ctx context.Context, req *sso.GetTvLoginRequest) (*sso.GetTvLoginResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	userCode, publicKey, status, err := a.deps.TV.Get(ctx, req.GetCode())
	if err != nil {
		return nil, tvError(err)
	}

	return &sso.GetTvLoginResponse{UserCode: userCode, PublicKey: publicKey, Status: status}, nil
}

func (a *authAPI) ClaimTvLogin(ctx context.Context, req *sso.ClaimTvLoginRequest) (*sso.ClaimTvLoginResponse, error) {
	accessToken, sessionID, err := cookieCredentials(ctx)
	if err != nil {
		return nil, err
	}

	if err = req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	tvSession, publicKey, err := a.deps.TV.Claim(ctx, accessToken, sessionID, req.GetCode())
	if err != nil {
		return nil, tvError(err)
	}

	return &sso.ClaimTvLoginResponse{SessionId: tvSession, PublicKey: publicKey}, nil
}

func (a *authAPI) FinishTvLogin(ctx context.Context, req *sso.FinishTvLoginRequest) (*sso.FinishTvLoginResponse, error) {
	accessToken, sessionID, err := cookieCredentials(ctx)
	if err != nil {
		return nil, err
	}

	if err = req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	if err = a.deps.TV.Finish(ctx, accessToken, sessionID, req.GetCode(), req.GetDeviceId()); err != nil {
		return nil, tvError(err)
	}

	return &sso.FinishTvLoginResponse{}, nil
}

func (a *authAPI) PollTvLogin(ctx context.Context, req *sso.PollTvLoginRequest) (*sso.PollTvLoginResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	poll, err := a.deps.TV.Poll(ctx, req.GetDeviceCode())
	if err != nil {
		return nil, tvError(err)
	}

	res := &sso.PollTvLoginResponse{Status: poll.Status}
	if poll.AccessToken == "" {
		return res, nil
	}

	res.SessionId = poll.SessionID
	res.AccessToken = poll.AccessToken
	res.RefreshToken = poll.RefreshToken
	res.AccessTokenExpiresAt = timestamppb.New(poll.AccessExpires)
	res.RefreshTokenExpiresAt = timestamppb.New(poll.RefreshExpires)
	res.DeviceId = poll.DeviceID
	res.Email = poll.Email

	return res, nil
}
