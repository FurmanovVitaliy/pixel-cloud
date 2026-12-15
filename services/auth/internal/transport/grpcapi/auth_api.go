package grpcapi

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/gateway"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/accounts"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/oauth"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/steam"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type authAPI struct {
	sso.UnimplementedAuthServer
	deps Deps
}

// New creates the auth gRPC API over the features.
func New(deps Deps) ServerAPI {
	return &authAPI{deps: deps}
}

// Errors returned by the auth API.
var (
	ErrInternal               = apperror.New("auth-api-service", "API-000", "Internal server error").WithGRPCCode(codes.Internal)
	ErrEmailAlreadyExists     = apperror.New("auth-api-service", "API-001", "This email is already associated with an existing account").WithGRPCCode(codes.AlreadyExists)
	ErrUsernameTaken          = apperror.New("auth-api-service", "API-002", "This username is already taken").WithGRPCCode(codes.AlreadyExists)
	ErrInvalidCredentials     = apperror.New("auth-api-service", "API-003", "Invalid email or password").WithGRPCCode(codes.Unauthenticated)
	ErrUserBlocked            = apperror.New("auth-api-service", "API-004", "This account has been blocked by the administrator").WithGRPCCode(codes.PermissionDenied)
	ErrSessionExpired         = apperror.New("auth-api-service", "API-005", "The session has expired or been revoked. Please log in again").WithGRPCCode(codes.Unauthenticated)
	ErrInvalidToken           = apperror.New("auth-api-service", "API-006", "The token is invalid or has expired. Please log in again").WithGRPCCode(codes.Unauthenticated)
	ErrUnsupportedProvider    = apperror.New("auth-api-service", "API-007", "This authentication provider is not supported at the moment").WithGRPCCode(codes.FailedPrecondition)
	ErrLocalAccountExists     = apperror.New("auth-api-service", "API-008", "A local account is already registered with this email").WithGRPCCode(codes.AlreadyExists)
	ErrInsufficientPrivileges = apperror.New("auth-api-service", "API-009", "You do not have the necessary permissions to perform this action").WithGRPCCode(codes.PermissionDenied)
	ErrValidationFailed       = apperror.New("auth-api-service", "API-010", "Validation failed").WithGRPCCode(codes.InvalidArgument)
	ErrUserNotFound           = apperror.New("auth-api-service", "API-011", "User not found").WithGRPCCode(codes.NotFound)
	ErrFailedToBlockUser      = apperror.New("auth-api-service", "API-012", "Failed to block user").WithGRPCCode(codes.Internal)
	ErrUnknownApp             = apperror.New("auth-api-service", "API-013", "Unknown application").WithGRPCCode(codes.InvalidArgument)
	ErrSessionNotFound        = apperror.New("auth-api-service", "API-014", "Session not found").WithGRPCCode(codes.NotFound)
	ErrInvalidInvite          = apperror.New("auth-api-service", "API-015", "The invite code is unknown, expired or already used").WithGRPCCode(codes.InvalidArgument)
	ErrRegistrationClosed     = apperror.New("auth-api-service", "API-016", "New accounts are created only with an invite").WithGRPCCode(codes.PermissionDenied)
	ErrInviteNotRevocable     = apperror.New("auth-api-service", "API-017", "The invite is already used or revoked").WithGRPCCode(codes.FailedPrecondition)
	ErrSteamNotConfigured     = apperror.New("auth-api-service", "API-018", "Linking a Steam account is not available").WithGRPCCode(codes.FailedPrecondition)
	ErrSteamLinkExpired       = apperror.New("auth-api-service", "API-019", "The Steam link expired; start it again").WithGRPCCode(codes.FailedPrecondition)
	ErrSteamNotConfirmed      = apperror.New("auth-api-service", "API-020", "Steam did not confirm the account").WithGRPCCode(codes.PermissionDenied)
	ErrSteamAlreadyLinked     = apperror.New("auth-api-service", "API-021", "This Steam account is linked to another user").WithGRPCCode(codes.AlreadyExists)
	// API-023 was ErrLegacyPassword (an old account's wrong password); retired, not reused.
	ErrEmailNotVerified = apperror.New("auth-api-service", "API-024", "Confirm your email first").WithGRPCCode(codes.FailedPrecondition)
	ErrBadCode          = apperror.New("auth-api-service", "API-025", "The code is wrong or has expired").WithGRPCCode(codes.InvalidArgument)
	ErrTooSoon          = apperror.New("auth-api-service", "API-026", "Too many emails, wait a little").WithGRPCCode(codes.ResourceExhausted)
	ErrTvLoginNotFound  = apperror.New("auth-api-service", "API-027", "This code is unknown or has expired").WithGRPCCode(codes.NotFound)
	ErrTvLoginClaimed   = apperror.New("auth-api-service", "API-028", "This TV was confirmed by another account").WithGRPCCode(codes.PermissionDenied)
	ErrTooManyLogins    = apperror.New("auth-api-service", "API-029", "Too many failed logins, wait a little").WithGRPCCode(codes.ResourceExhausted)
)

// internalOr maps the service errors every call shares; anything else is internal.
func internalOr(err error) error {
	if errors.Is(err, sessions.ErrAppNotFound) {
		return ErrUnknownApp
	}

	// Any call under a login meets an account whose email is not confirmed.
	if errors.Is(err, sessions.ErrEmailNotVerified) {
		return ErrEmailNotVerified
	}

	return ErrInternal
}

func (a *authAPI) Register(server *grpc.Server) {
	sso.RegisterAuthServer(server, a)
}

// Registration tells whether a new account needs an invite, as RegisterUser decides it.
func (a *authAPI) Registration(_ context.Context, _ *sso.RegistrationRequest) (*sso.RegistrationResponse, error) {
	return &sso.RegistrationResponse{InviteRequired: a.deps.Accounts.InviteRequired()}, nil
}

func (a *authAPI) RegisterUser(ctx context.Context, req *sso.RegisterRequest) (*sso.RegisterResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	err := a.deps.Accounts.Register(ctx, req.GetEmail(), req.GetUsername(), req.GetPassword(), req.GetInviteCode())
	if err != nil {
		if errors.Is(err, invites.ErrInvalidInvite) {
			return nil, ErrInvalidInvite.WithField("invite_code", "unknown, expired or used")
		}

		if errors.Is(err, accounts.ErrEmailAlreadyExists) {
			return nil, ErrEmailAlreadyExists
		}

		if errors.Is(err, accounts.ErrUsernameAlreadyExists) {
			return nil, ErrUsernameTaken
		}

		return nil, internalOr(err)
	}

	return &sso.RegisterResponse{
		Success: true,
		Message: "User registration completed successfully",
	}, nil
}

func (a *authAPI) Login(ctx context.Context, req *sso.LoginRequest) (*sso.LoginResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}
	// Extract user agent and client IP from the context
	userAgent := extractUserAgent(ctx)
	addressIP := extractClientIP(ctx)

	user, resp, err := a.deps.Accounts.Login(ctx, req.GetEmail(), req.GetPassword(), req.GetAppId(), addressIP, userAgent)
	if tooMany := tooManyLogins(err); tooMany != nil {
		return nil, tooMany
	}

	if err != nil {
		if errors.Is(err, account.ErrInvalidCredentials) {
			return nil, ErrInvalidCredentials
		}

		if errors.Is(err, account.ErrUserBlocked) {
			return nil, ErrUserBlocked
		}

		if errors.Is(err, account.ErrUnknownUser) {
			return nil, ErrInvalidCredentials
		}

		return nil, internalOr(err)
	}

	return &sso.LoginResponse{
		User: &sso.User{
			Email:     user.Email,
			Username:  user.Username,
			AvatarUrl: user.ShownAvatar(),
			Role:      sso.Role(user.Role),
			// The site keeps this user as who is logged in.
			EmailVerified: user.EmailConfirmed(),
		},
		SessionId:             resp.SessionID,
		AccessToken:           resp.AccessToken,
		RefreshToken:          resp.RefreshToken,
		AccessTokenExpiresAt:  timestamppb.New(resp.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(resp.RefreshTokenExpiresAt),
		Message:               "User logged in successfully",
	}, nil
}

func (a *authAPI) Logout(ctx context.Context, req *sso.LogoutRequest) (*sso.LogoutResponse, error) {
	sessionID, err := extractSessionID(ctx, req)
	if err != nil {
		// validation error
		return nil, err
	}

	if err := a.deps.Sessions.Logout(ctx, sessionID); err != nil {
		return nil, internalOr(err)
	}

	return &sso.LogoutResponse{
		Success: true,
		Message: "User logged out successfully",
	}, nil
}

func (a *authAPI) RefreshToken(ctx context.Context, req *sso.RefreshTokenRequest) (*sso.RefreshTokenResponse, error) {
	refreshToken, err := extractRefreshToken(ctx, req)
	if err != nil {
		// validation error
		return nil, err
	}
	// The user agent names a session opened before its client named itself.
	resp, err := a.deps.Sessions.Refresh(ctx, refreshToken, extractUserAgent(ctx))
	if err != nil {
		if errors.Is(err, account.ErrInvalidToken) || errors.Is(err, account.ErrUnknownUser) {
			return nil, ErrInvalidToken
		}

		if errors.Is(err, sessions.ErrSessionRevoked) || errors.Is(err, account.ErrUnknownSession) {
			return nil, ErrSessionExpired
		}

		if errors.Is(err, account.ErrUserBlocked) {
			return nil, ErrUserBlocked
		}

		return nil, internalOr(err)
	}

	out := &sso.RefreshTokenResponse{
		AccessToken:          resp.AccessToken,
		AccessTokenExpiresAt: timestamppb.New(resp.AccessTokenExpiresAt),
	}
	// No new refresh token: the one sent was replaced a moment ago, and the client keeps its own.
	if resp.RefreshToken != "" {
		out.RefreshToken = resp.RefreshToken
		out.RefreshTokenExpiresAt = timestamppb.New(resp.RefreshTokenExpiresAt)
	}

	return out, nil
}

func (a *authAPI) OAuth(ctx context.Context, req *sso.OAuthRequest) (*sso.OAuthResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	authURL, err := a.deps.OAuth.Begin(ctx, strings.ToLower(req.GetProvider().String()), req.GetAppId())
	if err != nil {
		if errors.Is(err, oauth.ErrProviderNotSupported) {
			return nil, ErrUnsupportedProvider
		}

		return nil, internalOr(err)
	}

	return &sso.OAuthResponse{
		AuthUrl:  authURL,
		Provider: req.GetProvider().String(),
	}, nil
}

func (a *authAPI) GithubCallback(ctx context.Context, req *sso.OAuthCallbackRequest) (*sso.OAuthCallbackResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}
	// Extract user agent and client IP from the context
	userAgent := extractUserAgent(ctx)
	userIP := extractClientIP(ctx)

	user, resp, err := a.deps.OAuth.Callback(ctx, strings.ToLower(sso.OAuthProvider_GITHUB.String()), req.GetCode(), req.GetState(), userIP, userAgent)
	if err != nil {
		if errors.Is(err, oauth.ErrLocalAccountExists) {
			return nil, ErrLocalAccountExists
		}

		if errors.Is(err, oauth.ErrRegistrationClosed) {
			return nil, ErrRegistrationClosed
		}

		if errors.Is(err, account.ErrUserBlocked) {
			return nil, ErrUserBlocked
		}

		if errors.Is(err, account.ErrInvalidToken) {
			return nil, ErrInvalidToken
		}

		return nil, internalOr(err)
	}

	return &sso.OAuthCallbackResponse{
		User: &sso.User{
			Email:     user.Email,
			Username:  user.Username,
			AvatarUrl: user.ShownAvatar(),
			Role:      sso.Role(user.Role),
			// The site keeps this user as who is logged in.
			EmailVerified: user.EmailConfirmed(),
		},
		SessionId:             resp.SessionID,
		AccessToken:           resp.AccessToken,
		RefreshToken:          resp.RefreshToken,
		AccessTokenExpiresAt:  timestamppb.New(resp.AccessTokenExpiresAt),
		RefreshTokenExpiresAt: timestamppb.New(resp.RefreshTokenExpiresAt),
		ClientAddress:         resp.ClientAdress,
		Message:               "User logged in successfully with GitHub",
	}, nil
}

func (a *authAPI) ActiveSessions(ctx context.Context, req *sso.ActiveSessionsRequest) (*sso.ActiveSessionsResponse, error) {
	accessToken, err := extractAccessToken(ctx, req)
	if err != nil {
		// validation error
		return nil, err
	}

	resp, err := a.deps.Sessions.List(ctx, accessToken, req.GetAppId())
	if err != nil {
		if errors.Is(err, account.ErrInvalidToken) {
			return nil, ErrInvalidToken
		}

		return nil, internalOr(err)
	}

	var activeSessions []*sso.Session
	for _, session := range resp {
		activeSessions = append(activeSessions, &sso.Session{
			// ip_address, user_agent and city stay unset: they are not kept.
			SessionId:    session.SessionID,
			Country:      session.Country,
			Device:       session.UserDevice,
			AppName:      session.AppName,
			Status:       sso.SessionStatus(session.Status),
			CreatedAt:    timestamppb.New(session.CreatedAt),
			LastActivity: timestamppb.New(session.LastActivity),
		})
	}

	return &sso.ActiveSessionsResponse{
		Sessions: activeSessions,
	}, nil
}

func (a *authAPI) RevokeSession(ctx context.Context, req *sso.RevokeSessionRequest) (*sso.RevokeSessionResponse, error) {
	accessToken, err := extractAccessToken(ctx, req)
	if err != nil {
		// validation error
		return nil, err
	}

	if err := a.deps.Sessions.Revoke(ctx, accessToken, req.GetAppId(), req.GetSessionId()); err != nil {
		if errors.Is(err, account.ErrInvalidToken) {
			return nil, ErrInvalidToken
		}
		// The target session, not the caller's: a foreign or unknown id.
		if errors.Is(err, account.ErrUnknownSession) {
			return nil, ErrSessionNotFound
		}

		return nil, internalOr(err)
	}

	return &sso.RevokeSessionResponse{
		Success: true,
		Message: fmt.Sprintf("Session with id %s revoked successfully", req.GetSessionId()),
	}, nil
}

func (a *authAPI) RevokeAppSessions(ctx context.Context, req *sso.RevokeAppSessionsRequest) (*sso.RevokeAppSessionsResponse, error) {
	accessToken, err := extractAccessToken(ctx, req)
	if err != nil {
		// validation error
		return nil, err
	}

	if err := a.deps.Sessions.RevokeApp(ctx, accessToken, req.GetAppId(), req.GetTargetAppId()); err != nil {
		if errors.Is(err, account.ErrInvalidToken) {
			return nil, ErrInvalidToken
		}

		return nil, internalOr(err)
	}

	return &sso.RevokeAppSessionsResponse{
		Success: true,
		Message: fmt.Sprintf("Sessions for app id %d revoked successfully", req.GetTargetAppId()),
	}, nil
}

func (a *authAPI) RevokeAllSessions(ctx context.Context, req *sso.RevokeAllSessionsRequest) (*sso.RevokeAllSessionsResponse, error) {
	accessToken, err := extractAccessToken(ctx, req)
	if err != nil {
		// validation error
		return nil, err
	}

	if err := a.deps.Sessions.RevokeAll(ctx, accessToken, req.GetAppId()); err != nil {
		if errors.Is(err, account.ErrInvalidToken) {
			return nil, ErrInvalidToken
		}

		return nil, internalOr(err)
	}

	return &sso.RevokeAllSessionsResponse{
		Success: true,
		Message: "All user sessions revoked successfully",
	}, nil
}

func (a *authAPI) BlockUser(ctx context.Context, req *sso.BlockUserRequest) (*sso.BlockUserResponse, error) {
	accessToken, err := extractAccessToken(ctx, req)
	if err != nil {
		// validation error
		return nil, err
	}

	if err := a.deps.Admin.Block(ctx, req.GetAppId(), accessToken, req.GetEmail()); err != nil {
		if errors.Is(err, account.ErrUnknownUser) {
			return nil, ErrUserNotFound.WithFields(apperror.ErrorFields{
				"email": req.Email,
			})
		}

		if errors.Is(err, admin.ErrBlockFailed) {
			return nil, ErrFailedToBlockUser
		}

		return nil, adminError(err)
	}

	return &sso.BlockUserResponse{
		Success: true,
		Message: fmt.Sprintf("user with %s email successfully blocked", req.Email),
	}, nil
}

// VerifyAccess answers another service, not a browser: the credentials come in the request
// fields, never from gateway metadata.
// SessionAlive is internal, like VerifyAccess: the gateway has no route to it.
func (a *authAPI) SessionAlive(ctx context.Context, req *sso.SessionAliveRequest) (*sso.SessionAliveResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	alive, err := a.deps.Sessions.SessionAlive(ctx, req.GetUserId(), req.GetSessionId())
	if err != nil {
		return nil, internalOr(err)
	}

	return &sso.SessionAliveResponse{Alive: alive}, nil
}

func (a *authAPI) VerifyAccess(ctx context.Context, req *sso.VerifyAccessRequest) (*sso.VerifyAccessResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	user, err := a.deps.Sessions.VerifyAccess(ctx, req.GetAccessToken(), req.GetSessionId())
	if err != nil {
		switch {
		case errors.Is(err, account.ErrInvalidToken):
			return nil, ErrInvalidToken
		case errors.Is(err, sessions.ErrSessionRevoked):
			return nil, ErrSessionExpired
		case errors.Is(err, account.ErrUserBlocked):
			return nil, ErrUserBlocked
		}

		return nil, internalOr(err)
	}

	return &sso.VerifyAccessResponse{
		UserId:   user.ID,
		Username: user.Username,
		Role:     sso.Role(user.Role),
		SteamId:  user.SteamID,
	}, nil
}

// CurrentUser answers a browser through the gateway: the access token and the server session
// come from its cookies. Missing cookies mean nobody is logged in.
func (a *authAPI) CurrentUser(ctx context.Context, _ *sso.CurrentUserRequest) (*sso.CurrentUserResponse, error) {
	md, isGateway := gateway.IsGatewayRequest(ctx)
	if !isGateway {
		return nil, ErrValidationFailed.WithFields(apperror.ErrorFields{
			"cause": "only a gateway request carries the cookies",
		})
	}

	cookies := gateway.ParseGatewayMetadata(md).GatewayCookies

	accessToken, sessionID := cookies["access_token"], cookies["session_id"]
	if !validTokenCookie(accessToken) || !validSessionCookie(sessionID) {
		return nil, ErrInvalidToken
	}

	// Me, not VerifyAccess: an account with its email unconfirmed is shown the code screen.
	user, err := a.deps.Sessions.Me(ctx, accessToken, sessionID)
	if err != nil {
		switch {
		case errors.Is(err, account.ErrInvalidToken):
			return nil, ErrInvalidToken
		case errors.Is(err, sessions.ErrSessionRevoked):
			return nil, ErrSessionExpired
		case errors.Is(err, account.ErrUserBlocked):
			return nil, ErrUserBlocked
		}

		return nil, internalOr(err)
	}

	return &sso.CurrentUserResponse{User: &sso.User{
		Email:         user.Email,
		Username:      user.Username,
		AvatarUrl:     user.ShownAvatar(),
		Role:          sso.Role(user.Role),
		SteamId:       steamIDString(user.SteamID),
		EmailVerified: user.EmailConfirmed(),
	}}, nil
}

func steamIDString(id uint64) string {
	if id == 0 {
		return ""
	}

	return strconv.FormatUint(id, 10)
}

// cookieCredentials: the access token and the server session of a browser's request through
// the gateway; missing cookies are ErrInvalidToken.
func cookieCredentials(ctx context.Context) (accessToken, sessionID string, err error) {
	md, isGateway := gateway.IsGatewayRequest(ctx)
	if !isGateway {
		return "", "", ErrValidationFailed.WithFields(apperror.ErrorFields{
			"cause": "only a gateway request carries the cookies",
		})
	}

	cookies := gateway.ParseGatewayMetadata(md).GatewayCookies

	accessToken, sessionID = cookies["access_token"], cookies["session_id"]
	if !validTokenCookie(accessToken) || !validSessionCookie(sessionID) {
		return "", "", ErrInvalidToken
	}

	return accessToken, sessionID, nil
}

// steamError maps the errors of linking a Steam account and of checking the caller.
func steamError(err error) error {
	switch {
	case errors.Is(err, account.ErrInvalidToken):
		return ErrInvalidToken
	case errors.Is(err, sessions.ErrSessionRevoked):
		return ErrSessionExpired
	case errors.Is(err, account.ErrUserBlocked):
		return ErrUserBlocked
	case errors.Is(err, steam.ErrNotConfigured):
		return ErrSteamNotConfigured
	case errors.Is(err, steam.ErrLinkExpired):
		return ErrSteamLinkExpired
	case errors.Is(err, steam.ErrNotConfirmed):
		return ErrSteamNotConfirmed
	case errors.Is(err, steam.ErrAlreadyLinked):
		return ErrSteamAlreadyLinked
	}

	return internalOr(err)
}

func (a *authAPI) SteamLink(ctx context.Context, _ *sso.SteamLinkRequest) (*sso.SteamLinkResponse, error) {
	accessToken, sessionID, err := cookieCredentials(ctx)
	if err != nil {
		return nil, err
	}

	authURL, err := a.deps.Steam.Link(ctx, accessToken, sessionID)
	if err != nil {
		return nil, steamError(err)
	}

	return &sso.SteamLinkResponse{AuthUrl: authURL}, nil
}

func (a *authAPI) SteamCallback(ctx context.Context, req *sso.SteamCallbackRequest) (*sso.SteamCallbackResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrValidationFailed
	}

	answer := url.Values{}
	for key, value := range req.GetAnswer() {
		answer.Set(key, value)
	}

	steamID, err := a.deps.Steam.Callback(ctx, req.GetAccessToken(), req.GetSessionId(), req.GetState(), answer)
	if err != nil {
		return nil, steamError(err)
	}

	return &sso.SteamCallbackResponse{SteamId: steamIDString(steamID)}, nil
}

func (a *authAPI) SteamUnlink(ctx context.Context, _ *sso.SteamUnlinkRequest) (*sso.SteamUnlinkResponse, error) {
	accessToken, sessionID, err := cookieCredentials(ctx)
	if err != nil {
		return nil, err
	}

	if err := a.deps.Steam.Unlink(ctx, accessToken, sessionID); err != nil {
		return nil, steamError(err)
	}

	return &sso.SteamUnlinkResponse{}, nil
}

func (a *authAPI) CreateInvite(ctx context.Context, req *sso.CreateInviteRequest) (*sso.CreateInviteResponse, error) {
	accessToken, err := extractAccessToken(ctx, req)
	if err != nil {
		return nil, err
	}

	id, code, expiresAt, err := a.deps.Invites.Create(ctx, req.GetAppId(), accessToken)
	if err != nil {
		return nil, adminError(err)
	}

	return &sso.CreateInviteResponse{Id: id, Code: code, ExpiresAt: timestamppb.New(expiresAt)}, nil
}

func (a *authAPI) RevokeInvite(ctx context.Context, req *sso.RevokeInviteRequest) (*sso.RevokeInviteResponse, error) {
	accessToken, err := extractAccessToken(ctx, req)
	if err != nil {
		return nil, err
	}

	if err := a.deps.Invites.Revoke(ctx, req.GetAppId(), accessToken, req.GetId()); err != nil {
		if errors.Is(err, invites.ErrInvalidInvite) {
			// Used meanwhile, or already revoked.
			return nil, ErrInviteNotRevocable
		}

		return nil, adminError(err)
	}

	return &sso.RevokeInviteResponse{Success: true}, nil
}

func (a *authAPI) Invites(ctx context.Context, req *sso.InvitesRequest) (*sso.InvitesResponse, error) {
	accessToken, err := extractAccessToken(ctx, req)
	if err != nil {
		return nil, err
	}

	list, err := a.deps.Invites.List(ctx, req.GetAppId(), accessToken)
	if err != nil {
		return nil, adminError(err)
	}

	resp := &sso.InvitesResponse{Invites: make([]*sso.Invite, 0, len(list))}
	for _, inv := range list {
		// used_by and used_at stay unset: a used invite is deleted.
		resp.Invites = append(resp.Invites, &sso.Invite{
			Id:        inv.ID,
			Role:      sso.Role(inv.Role),
			CreatedAt: timestamppb.New(inv.CreatedAt),
			ExpiresAt: timestamppb.New(inv.ExpiresAt),
		})
	}

	return resp, nil
}

// adminError maps the errors of a call only an ADMIN may make.
func adminError(err error) error {
	switch {
	case errors.Is(err, account.ErrInvalidToken):
		return ErrInvalidToken
	case errors.Is(err, sessions.ErrSessionRevoked):
		return ErrSessionExpired
	case errors.Is(err, account.ErrUserBlocked):
		return ErrUserBlocked
	case errors.Is(err, sessions.ErrNotAdmin):
		return ErrInsufficientPrivileges
	}

	return internalOr(err)
}

// passwordError maps the errors of the password calls.
func passwordError(err error) error {
	switch {
	case errors.Is(err, account.ErrInvalidToken):
		return ErrInvalidToken
	case errors.Is(err, sessions.ErrSessionRevoked):
		return ErrSessionExpired
	case errors.Is(err, account.ErrUserBlocked):
		return ErrUserBlocked
	case errors.Is(err, account.ErrInvalidCredentials):
		return ErrInvalidCredentials
	}

	return internalOr(err)
}

func (a *authAPI) ChangePassword(ctx context.Context, req *sso.ChangePasswordRequest) (*sso.ChangePasswordResponse, error) {
	accessToken, sessionID, err := cookieCredentials(ctx)
	if err != nil {
		return nil, err
	}

	if err = req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrValidationFailed)
	}

	if err := a.deps.Accounts.ChangePassword(ctx, accessToken, sessionID, req.GetOldPassword(), req.GetNewPassword()); err != nil {
		return nil, passwordError(err)
	}

	return &sso.ChangePasswordResponse{}, nil
}

// RecoveryAccount is internal: the hub asks which account a recovery file resets.
func (a *authAPI) RecoveryAccount(ctx context.Context, req *sso.RecoveryAccountRequest) (*sso.RecoveryAccountResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrValidationFailed)
	}

	id, err := a.deps.Accounts.RecoveryAccount(ctx, req.GetEmail())
	if err != nil {
		return nil, internalOr(err)
	}

	return &sso.RecoveryAccountResponse{UserId: id}, nil
}

// ResetPasswordByRecovery is internal: the hub has checked the recovery file.
func (a *authAPI) ResetPasswordByRecovery(ctx context.Context, req *sso.ResetPasswordByRecoveryRequest) (*sso.ResetPasswordByRecoveryResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrValidationFailed)
	}

	if err := a.deps.Accounts.ResetPasswordByRecovery(ctx, req.GetUserId(), req.GetNewPassword()); err != nil {
		return nil, passwordError(err)
	}

	return &sso.ResetPasswordByRecoveryResponse{}, nil
}

// emailError maps the errors of the emailed codes and links.
func emailError(err error) error {
	switch {
	case errors.Is(err, mailing.ErrBadCode):
		return ErrBadCode
	case errors.Is(err, mailing.ErrTooSoon):
		return ErrTooSoon
	}

	return passwordError(err)
}

func (a *authAPI) VerifyEmail(ctx context.Context, req *sso.VerifyEmailRequest) (*sso.VerifyEmailResponse, error) {
	accessToken, sessionID, err := cookieCredentials(ctx)
	if err != nil {
		return nil, err
	}

	if err = req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrBadCode)
	}

	if err := a.deps.Mailing.VerifyEmail(ctx, accessToken, sessionID, req.GetCode()); err != nil {
		return nil, emailError(err)
	}

	return &sso.VerifyEmailResponse{}, nil
}

func (a *authAPI) ResendVerification(ctx context.Context, _ *sso.ResendVerificationRequest) (*sso.ResendVerificationResponse, error) {
	accessToken, sessionID, err := cookieCredentials(ctx)
	if err != nil {
		return nil, err
	}

	if err := a.deps.Mailing.SendVerification(ctx, accessToken, sessionID); err != nil {
		return nil, emailError(err)
	}

	return &sso.ResendVerificationResponse{}, nil
}

func (a *authAPI) RequestPasswordReset(ctx context.Context, req *sso.RequestPasswordResetRequest) (*sso.RequestPasswordResetResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrValidationFailed)
	}

	if err := a.deps.Mailing.RequestPasswordReset(ctx, req.GetEmail()); err != nil {
		return nil, internalOr(err)
	}

	return &sso.RequestPasswordResetResponse{}, nil
}

func (a *authAPI) ResetPasswordByCode(ctx context.Context, req *sso.ResetPasswordByCodeRequest) (*sso.ResetPasswordByCodeResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrValidationFailed)
	}

	if err := a.deps.Mailing.ResetPasswordByCode(ctx, req.GetEmail(), req.GetCode(), req.GetNewPassword()); err != nil {
		return nil, emailError(err)
	}

	return &sso.ResetPasswordByCodeResponse{}, nil
}

// CheckPassword is internal: the hub makes a recovery device only with the password.
func (a *authAPI) CheckPassword(ctx context.Context, req *sso.CheckPasswordRequest) (*sso.CheckPasswordResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrValidationFailed)
	}

	ok, err := a.deps.Accounts.CheckPassword(ctx, req.GetUserId(), req.GetPassword())
	if err != nil {
		return nil, internalOr(err)
	}

	return &sso.CheckPasswordResponse{Ok: ok}, nil
}

// NotifyAccount is internal: the hub tells the player of a change to their keys.
func (a *authAPI) NotifyAccount(ctx context.Context, req *sso.NotifyAccountRequest) (*sso.NotifyAccountResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrValidationFailed)
	}

	if err := a.deps.Mailing.Notify(ctx, req.GetUserId(), req.GetEvent(), req.GetDeviceName()); err != nil {
		return nil, internalOr(err)
	}

	return &sso.NotifyAccountResponse{}, nil
}

// tooManyLogins tells a refused email when to try again; nil for any other error.
func tooManyLogins(err error) error {
	var tooMany *accounts.TooManyLoginsError
	if !errors.As(err, &tooMany) {
		return nil
	}

	return ErrTooManyLogins.WithField("retry_after", strconv.Itoa(int(tooMany.RetryAfter.Seconds())))
}
