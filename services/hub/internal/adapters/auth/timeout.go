package auth

import (
	"context"
	"time"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"google.golang.org/grpc"
)

// WithTimeout bounds every call of client to auth by timeout, so an unresponsive auth turns into
// Unavailable instead of holding the player's request.
func WithTimeout(client sso.AuthClient, timeout time.Duration) sso.AuthClient {
	return timeoutAuth{client, timeout}
}

// timeoutAuth is WithTimeout's client.
type timeoutAuth struct {
	sso.AuthClient
	timeout time.Duration
}

func (a timeoutAuth) VerifyAccess(ctx context.Context, in *sso.VerifyAccessRequest, opts ...grpc.CallOption) (*sso.VerifyAccessResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	return a.AuthClient.VerifyAccess(ctx, in, opts...)
}

func (a timeoutAuth) SessionAlive(ctx context.Context, in *sso.SessionAliveRequest, opts ...grpc.CallOption) (*sso.SessionAliveResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	return a.AuthClient.SessionAlive(ctx, in, opts...)
}

func (a timeoutAuth) RecoveryAccount(ctx context.Context, in *sso.RecoveryAccountRequest, opts ...grpc.CallOption) (*sso.RecoveryAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	return a.AuthClient.RecoveryAccount(ctx, in, opts...)
}

func (a timeoutAuth) ResetPasswordByRecovery(ctx context.Context, in *sso.ResetPasswordByRecoveryRequest, opts ...grpc.CallOption) (*sso.ResetPasswordByRecoveryResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	return a.AuthClient.ResetPasswordByRecovery(ctx, in, opts...)
}

func (a timeoutAuth) CheckPassword(ctx context.Context, in *sso.CheckPasswordRequest, opts ...grpc.CallOption) (*sso.CheckPasswordResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	return a.AuthClient.CheckPassword(ctx, in, opts...)
}

func (a timeoutAuth) NotifyAccount(ctx context.Context, in *sso.NotifyAccountRequest, opts ...grpc.CallOption) (*sso.NotifyAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	return a.AuthClient.NotifyAccount(ctx, in, opts...)
}
