package auth

import (
	"context"
	"fmt"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	grpclib "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// accessVerifier is the part of the auth client the hub uses.
type accessVerifier interface {
	VerifyAccess(ctx context.Context, in *sso.VerifyAccessRequest, opts ...grpclib.CallOption) (*sso.VerifyAccessResponse, error)
	SessionAlive(ctx context.Context, in *sso.SessionAliveRequest, opts ...grpclib.CallOption) (*sso.SessionAliveResponse, error)
}

// Verifier asks auth who the player is.
type Verifier struct {
	auth accessVerifier
}

// NewVerifier creates a Verifier backed by the given auth client.
func NewVerifier(auth accessVerifier) *Verifier {
	return &Verifier{auth: auth}
}

// VerifyPlayer asks auth who the player is by their credentials.
func (v *Verifier) VerifyPlayer(ctx context.Context, creds play.Credentials) (play.Player, error) {
	resp, err := v.auth.VerifyAccess(ctx, &sso.VerifyAccessRequest{
		AccessToken: creds.AccessToken,
		SessionId:   creds.SessionID,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.Unauthenticated, codes.InvalidArgument:
			return play.Player{}, play.ErrUnauthenticated
		// FailedPrecondition: the account has not confirmed its email yet.
		case codes.PermissionDenied, codes.FailedPrecondition:
			return play.Player{}, play.ErrForbidden
		case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
			return play.Player{}, play.ErrAuthUnavailable
		case codes.OK, codes.Unknown, codes.NotFound, codes.AlreadyExists,
			codes.ResourceExhausted, codes.Aborted,
			codes.OutOfRange, codes.Unimplemented, codes.Internal, codes.DataLoss:
			return play.Player{}, fmt.Errorf("auth.VerifyAccess: %w", err)
		}
	}

	return play.Player{UserID: resp.GetUserId(), Username: resp.GetUsername(), SteamID: resp.GetSteamId()}, nil
}

// LoginAlive asks auth whether the player's login session still holds.
func (v *Verifier) LoginAlive(ctx context.Context, userID int64, loginSession string) (bool, error) {
	resp, err := v.auth.SessionAlive(ctx, &sso.SessionAliveRequest{UserId: userID, SessionId: loginSession})
	if err != nil {
		return false, fmt.Errorf("auth.SessionAlive: %w", err)
	}

	return resp.GetAlive(), nil
}

// recoveryClient is the part of the auth client a password reset with the recovery file uses.
type recoveryClient interface {
	RecoveryAccount(ctx context.Context, in *sso.RecoveryAccountRequest, opts ...grpclib.CallOption) (*sso.RecoveryAccountResponse, error)
	ResetPasswordByRecovery(ctx context.Context, in *sso.ResetPasswordByRecoveryRequest, opts ...grpclib.CallOption) (*sso.ResetPasswordByRecoveryResponse, error)
	CheckPassword(ctx context.Context, in *sso.CheckPasswordRequest, opts ...grpclib.CallOption) (*sso.CheckPasswordResponse, error)
	NotifyAccount(ctx context.Context, in *sso.NotifyAccountRequest, opts ...grpclib.CallOption) (*sso.NotifyAccountResponse, error)
}

// RecoveryAccounts asks auth about an account for the player's keys: the account of a
// recovery file, its password reset, the password check and the notices.
type RecoveryAccounts struct {
	auth recoveryClient
}

// NewRecoveryAccounts creates RecoveryAccounts backed by the given auth client.
func NewRecoveryAccounts(auth recoveryClient) *RecoveryAccounts {
	return &RecoveryAccounts{auth: auth}
}

// RecoveryAccount is the id of the local, unblocked account of the email, or 0.
func (r *RecoveryAccounts) RecoveryAccount(ctx context.Context, email string) (int64, error) {
	resp, err := r.auth.RecoveryAccount(ctx, &sso.RecoveryAccountRequest{Email: email})
	if err != nil {
		if status.Code(err) == codes.InvalidArgument {
			return 0, nil
		}

		return 0, fmt.Errorf("auth.RecoveryAccount: %w", err)
	}

	return resp.GetUserId(), nil
}

// ResetPasswordByRecovery gives the account a new password and ends its sessions.
func (r *RecoveryAccounts) ResetPasswordByRecovery(ctx context.Context, userID int64, newPassword string) error {
	if _, err := r.auth.ResetPasswordByRecovery(ctx, &sso.ResetPasswordByRecoveryRequest{UserId: userID, NewPassword: newPassword}); err != nil {
		return fmt.Errorf("auth.ResetPasswordByRecovery: %w", err)
	}

	return nil
}

// CheckPassword tells whether the login value is the account's password.
func (r *RecoveryAccounts) CheckPassword(ctx context.Context, userID int64, password string) (bool, error) {
	resp, err := r.auth.CheckPassword(ctx, &sso.CheckPasswordRequest{UserId: userID, Password: password})
	if err != nil {
		if status.Code(err) == codes.InvalidArgument {
			return false, nil
		}

		return false, fmt.Errorf("auth.CheckPassword: %w", err)
	}

	return resp.GetOk(), nil
}

// NotifyAccount asks auth to email the account a notice of a change to its keys.
func (r *RecoveryAccounts) NotifyAccount(ctx context.Context, userID int64, event, deviceName string) error {
	if _, err := r.auth.NotifyAccount(ctx, &sso.NotifyAccountRequest{UserId: userID, Event: event, DeviceName: deviceName}); err != nil {
		return fmt.Errorf("auth.NotifyAccount: %w", err)
	}

	return nil
}
