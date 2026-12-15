package grpcapi

import (
	"context"
	"net/url"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
)

// Accounts registers, logs in and keeps the passwords of accounts (domain/accounts).
type Accounts interface {
	Register(ctx context.Context, email, username, password, inviteCode string) error
	InviteRequired() bool
	Login(ctx context.Context, email, password string, appID int32, ip, userAgent string) (account.User, account.LoginResponse, error)
	ChangePassword(ctx context.Context, accessToken, sessionID, oldPassword, newPassword string) error
	RecoveryAccount(ctx context.Context, email string) (int64, error)
	ResetPasswordByRecovery(ctx context.Context, userID int64, newPassword string) error
	CheckPassword(ctx context.Context, userID int64, password string) (bool, error)
}

// Sessions is the login sessions and the check of a caller (domain/sessions).
type Sessions interface {
	Logout(ctx context.Context, sessionID string) error
	Refresh(ctx context.Context, refreshToken, agent string) (account.RefreshTokenResponse, error)
	List(ctx context.Context, accessToken string, appID int32) ([]account.SessionResponce, error)
	Revoke(ctx context.Context, accessToken string, appID int32, sessionID string) error
	RevokeApp(ctx context.Context, accessToken string, appID, targetAppID int32) error
	RevokeAll(ctx context.Context, accessToken string, appID int32) error
	VerifyAccess(ctx context.Context, accessToken, sessionID string) (account.User, error)
	Me(ctx context.Context, accessToken, sessionID string) (account.User, error)
	SessionAlive(ctx context.Context, userID int64, sessionID string) (bool, error)
}

// Mailing is the emailed codes and notices (domain/mailing).
type Mailing interface {
	SendVerification(ctx context.Context, accessToken, sessionID string) error
	VerifyEmail(ctx context.Context, accessToken, sessionID, code string) error
	RequestPasswordReset(ctx context.Context, email string) error
	ResetPasswordByCode(ctx context.Context, email, code, newPassword string) error
	Notify(ctx context.Context, userID int64, event, deviceName string) error
}

// Invites is the invites of the site's ADMIN (domain/invites).
type Invites interface {
	Create(ctx context.Context, appID int32, accessToken string) (id int64, code string, expiresAt time.Time, err error)
	Revoke(ctx context.Context, appID int32, accessToken string, id int64) error
	List(ctx context.Context, appID int32, accessToken string) ([]invites.Invite, error)
}

// OAuth is the login through GitHub (domain/oauth).
type OAuth interface {
	Begin(ctx context.Context, providerName string, appID int32) (string, error)
	Callback(ctx context.Context, providerName, code, state, ip, userAgent string) (account.User, account.LoginResponse, error)
}

// Steam is linking a Steam account (domain/steam).
type Steam interface {
	Link(ctx context.Context, accessToken, sessionID string) (string, error)
	Callback(ctx context.Context, accessToken, sessionID, state string, answer url.Values) (uint64, error)
	Unlink(ctx context.Context, accessToken, sessionID string) error
}

// TV is signing the TV app in (domain/tvlogin).
type TV interface {
	Start(ctx context.Context, appID int32, publicKey, clientIP string) (userCode, deviceCode string, expiresAt time.Time, err error)
	Get(ctx context.Context, code string) (userCode, publicKey, status string, err error)
	Claim(ctx context.Context, accessToken, sessionID, code string) (tvSessionID, publicKey string, err error)
	Finish(ctx context.Context, accessToken, sessionID, code, deviceID string) error
	Poll(ctx context.Context, deviceCode string) (tvlogin.PollResult, error)
}

// SiteAdmin is what an ADMIN does to other accounts on the site (domain/admin).
type SiteAdmin interface {
	Block(ctx context.Context, appID int32, accessToken, email string) error
}

// Deps are the features the main listener calls.
type Deps struct {
	Accounts Accounts
	Sessions Sessions
	Mailing  Mailing
	Invites  Invites
	OAuth    OAuth
	Steam    Steam
	TV       TV
	Admin    SiteAdmin
}
