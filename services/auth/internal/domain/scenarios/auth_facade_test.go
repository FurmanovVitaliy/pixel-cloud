// The scenarios drive the features wired to each other the way internal/app wires them, through
// AuthService: one value that hands each call over to its feature, kept for these tests. They are
// the behavior auth had before it was split into features, and stay as its check.
package scenarios_test

import (
	"context"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/accounts"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/oauth"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/steam"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
)

// AuthService hands each call over to its feature.
type AuthService struct {
	log             *slog.Logger
	userProvider    UserProvider
	sessionProvider SessionProvider
	// sessions opens, checks and ends the login sessions.
	sessions *sessions.Service
	// email sends the codes and notices; without mail (WithMail) it asks no one to confirm.
	email *mailing.Service
	// tv signs the TV app in.
	tv *tvlogin.Service
	// oauth logs players in through GitHub.
	oauth *oauth.Service
	// invitations makes the invites and registers with them; nil, anyone registers.
	invitations *invites.Service
	// Registration switches: both off, an account needs an invite.
	openRegistration bool
	// steam links players' Steam accounts; nil without it in the config.
	steam *steam.Service
	// loginLimit refuses an email that failed to log in too often; nil, no limit.
	loginLimit LoginLimiter
}

// InviteProvider stores the invites accounts are created with.
type InviteProvider interface {
	CreateInvite(ctx context.Context, codeHash []byte, role int32, createdBy int64, expiresAt time.Time) (int64, error)
	Invites(ctx context.Context) ([]invites.Invite, error)
	RevokeInvite(ctx context.Context, id int64) error
	DeleteExpiredInvites(ctx context.Context) (int64, error)
	RegisterWithInvite(ctx context.Context, codeHash []byte, email, username, passHash string) error
}

// CityResolver names the city and the country of an IP address; either is "" when unknown.
type CityResolver interface {
	Place(ip string) (city, country string)
}

// UserProvider is the user provider.
type UserProvider interface {
	Register(ctx context.Context, email, username, passHash, avatarURL, provider string) (err error)
	UserByEmail(ctx context.Context, email string) (user account.User, err error)
	UserByID(ctx context.Context, userID int64) (user account.User, err error)
	Update(ctx context.Context, userID int64, email, username, passHash, avatarURL *string, isBlocked *bool) error
}

// AppProvider is the app provider.
type AppProvider interface {
	App(ctx context.Context, appID int32) (app account.App, err error)
}

// SessionProvider is the session provider.
type SessionProvider interface {
	Create(ctx context.Context, key account.SessionKey, appName, device, country, refreshHash, refreshSecret string, exp time.Time) error
	GetByID(ctx context.Context, key account.SessionKey) (account.Session, error)
	GetBySessionID(ctx context.Context, sessionID string) (account.Session, error)
	GetByParam(ctx context.Context, key account.SessionKey) ([]account.Session, error)
	Revoke(ctx context.Context, sessionID string) error
	// RotateRefresh replaces the session's refresh token hash presentedHash by nextHash at once,
	// for ttl; a hash replaced less than grace ago is RefreshGrace, any other RefreshReused.
	RotateRefresh(ctx context.Context, session account.Session, presentedHash, nextHash string, ttl, grace time.Duration) (account.RefreshRotation, error)
	// Touch records activity of the session.
	Touch(ctx context.Context, sessionID string) error
	// NameDevice records a device name learned after the session was opened.
	NameDevice(ctx context.Context, sessionID, device string) error
	SaveOAuthSession(ctx context.Context, appID int32, provider, session, state string) error
	GetOAuthSession(ctx context.Context, provider, state string) (account.OAuthSession, error)
	// SaveTvLogin keeps a TV sign-in ticket until its ExpiresAt.
	SaveTvLogin(ctx context.Context, ticket tvlogin.Ticket) error
	// TvLogin is the ticket of a device code; TvLoginByUserCode is the same by the short code.
	TvLogin(ctx context.Context, deviceCode string) (tvlogin.Ticket, error)
	TvLoginByUserCode(ctx context.Context, userCode string) (tvlogin.Ticket, error)
}

// Errors returned by the auth service; the ones of other packages are named here for the
// transport until it reaches the features themselves.
var (
	ErrEmailAlreadyExists    = accounts.ErrEmailAlreadyExists
	ErrUsernameAlreadyExists = accounts.ErrUsernameAlreadyExists
	ErrInvalidCredentials    = account.ErrInvalidCredentials
	ErrUserBlocked           = account.ErrUserBlocked
	ErrSessionRevoked        = sessions.ErrSessionRevoked
	ErrSessionNotFound       = account.ErrUnknownSession
	ErrInvalidToken          = account.ErrInvalidToken
	ErrUserNotFound          = account.ErrUnknownUser
	ErrProviderNotSupported  = oauth.ErrProviderNotSupported
	ErrLocalAccountExists    = oauth.ErrLocalAccountExists
	ErrNotAdmin              = sessions.ErrNotAdmin
	ErrBlockUserFailed       = admin.ErrBlockFailed
	ErrAppNotFound           = sessions.ErrAppNotFound
	ErrInvalidInvite         = invites.ErrInvalidInvite
	ErrRegistrationClosed    = oauth.ErrRegistrationClosed
	// AS-016 was ErrLegacyPassword: an account from before the derived password told the browser to
	// send the password itself, and so told anyone that the email has an account. Such an account
	// now gets a new password by the emailed code.
)

// New creates a new instance of the Auth service.
func New(
	log *slog.Logger,
	userProvider UserProvider,
	appProvider AppProvider,
	appSecrets map[int32]string,
	sessionProvider SessionProvider,
	accessTokenTTL time.Duration,
	refreshTokenTTL time.Duration,
) *AuthService {
	a := &AuthService{
		log:             log,
		userProvider:    userProvider,
		sessionProvider: sessionProvider,
		sessions:        sessions.New(log, userProvider, appProvider, appSecrets, sessionProvider, accessTokenTTL, refreshTokenTTL),
	}
	a.sessions.WithAvatars(a)
	a.email = mailing.New(log, userProvider, a.sessions, a.sessions)
	a.tv = tvlogin.New(log, sessionProvider, a.sessions, a.sessions, a.sessions)
	a.oauth = oauth.New(log, sessionProvider, userProvider, a.sessions, a)

	return a
}

// WithCities makes the session list name the country of each session's address.
func (a *AuthService) WithCities(cities CityResolver) *AuthService {
	if cities != nil {
		a.sessions.WithPlaces(cities)
	}

	return a
}

// WithInvites makes registration take an invite code. open lets anyone register
// without one, oauthCreatesUsers lets an OAuth login create an account; both are off in a
// closed circle.
func (a *AuthService) WithInvites(store InviteProvider, open, oauthCreatesUsers bool) *AuthService {
	a.invitations = invites.New(a.log, store, a.sessions)
	a.openRegistration = open
	a.oauth.CreatesUsers(oauthCreatesUsers)

	return a
}

// Register registers a new account with a password of its own (accounts.Service.Register).
func (a *AuthService) Register(ctx context.Context, address, username, password, inviteCode string) error {
	return a.accounts().Register(ctx, address, username, password, inviteCode)
}

// accounts is the accounts feature over what the With methods set.
func (a *AuthService) accounts() *accounts.Service {
	deps := accounts.Deps{Users: a.userProvider, Sessions: a.sessions, Notices: a.email, Avatars: a, LoginLimit: a.loginLimit}
	if !a.openRegistration && a.invitations != nil {
		deps.Invites = a.invitations
	}

	return accounts.New(a.log, deps)
}

// OAuth returns the provider's authorization URL to start an OAuth login.
func (a *AuthService) OAuth(ctx context.Context, providerName string, appID int32) (authURL string, err error) {
	return a.oauth.Begin(ctx, providerName, appID)
}

// OAuthCallback completes an OAuth login with the provider's code and state.
func (a *AuthService) OAuthCallback(ctx context.Context, providerName, code, state, userIP, userAgent string) (user account.User, resp account.LoginResponse, err error) {
	return a.oauth.Callback(ctx, providerName, code, state, userIP, userAgent)
}

// Login authenticates the user by email and password and opens a session.
func (a *AuthService) Login(ctx context.Context, address, password string, appID int32, userIP, userAgent string) (account.User, account.LoginResponse, error) {
	return a.accounts().Login(ctx, address, password, appID, userIP, userAgent)
}

// Logout closes the session.
func (a *AuthService) Logout(ctx context.Context, sessionID string) error {
	return a.sessions.Logout(ctx, sessionID)
}

// RefreshToken exchanges the refresh token for a new token pair.
func (a *AuthService) RefreshToken(ctx context.Context, refreshToken, _, agent string) (account.RefreshTokenResponse, error) {
	return a.sessions.Refresh(ctx, refreshToken, agent)
}

// Sessions lists the sessions of the access token's user.
func (a *AuthService) Sessions(ctx context.Context, accessToken string, appID int32) ([]account.SessionResponce, error) {
	return a.sessions.List(ctx, accessToken, appID)
}

// RevokeSession revokes one session of the access token's user.
func (a *AuthService) RevokeSession(ctx context.Context, accessToken string, appID int32, sessionID string) error {
	return a.sessions.Revoke(ctx, accessToken, appID, sessionID)
}

// RevokeAppSession revokes the access token's user's sessions in the target app.
func (a *AuthService) RevokeAppSession(ctx context.Context, accessToken string, appID, targetAppID int32) error {
	return a.sessions.RevokeApp(ctx, accessToken, appID, targetAppID)
}

// RevokeAllSession revokes all sessions of the access token's user.
func (a *AuthService) RevokeAllSession(ctx context.Context, accessToken string, appID int32) error {
	return a.sessions.RevokeAll(ctx, accessToken, appID)
}

// SessionAlive reports whether the user's login session still holds (sessions.Service.SessionAlive).
func (a *AuthService) SessionAlive(ctx context.Context, userID int64, sessionID string) (bool, error) {
	return a.sessions.SessionAlive(ctx, userID, sessionID)
}

// VerifyAccess tells another service who the caller of a browser request is
// (sessions.Service.VerifyAccess).
func (a *AuthService) VerifyAccess(ctx context.Context, accessToken, sessionID string) (account.User, error) {
	return a.sessions.VerifyAccess(ctx, accessToken, sessionID)
}

// Me is VerifyAccess that lets an account with its email unconfirmed through: the site asks it for
// the code.
func (a *AuthService) Me(ctx context.Context, accessToken, sessionID string) (account.User, error) {
	return a.sessions.Me(ctx, accessToken, sessionID)
}

// BlockUser blocks the user with the email; the caller must be an admin.
func (a *AuthService) BlockUser(ctx context.Context, appID int32, accessToken, email string) error {
	return admin.NewSite(a.log, a.sessions, a.userProvider, a.sessions).Block(ctx, appID, accessToken, email)
}

// AdminService is the owner's view of auth (admin.Service).
type AdminService = admin.Service

// ErrLastAdmin means the account is the only ADMIN (admin.ErrLastAdmin).
var ErrLastAdmin = admin.ErrLastAdmin

// AdminUsers is admin.Users, under the name the app knows.
type AdminUsers = admin.Users

// NewAdmin creates the owner's view over the stores.
func NewAdmin(log *slog.Logger, users AdminUsers, store admin.Sessions, inviteStore InviteProvider) *AdminService {
	return admin.New(log, users, store, invites.New(log, inviteStore, nil))
}

// CreateInvite makes a one-time invite to an account with the USER role; ADMIN only.
func (a *AuthService) CreateInvite(ctx context.Context, appID int32, accessToken string) (id int64, code string, expiresAt time.Time, err error) {
	return a.invitations.Create(ctx, appID, accessToken)
}

// RevokeInvite deletes an invite nobody has used yet; ADMIN only.
func (a *AuthService) RevokeInvite(ctx context.Context, appID int32, accessToken string, id int64) error {
	return a.invitations.Revoke(ctx, appID, accessToken, id)
}

// DeleteExpiredInvites removes the invites that expired unused.
func (a *AuthService) DeleteExpiredInvites(ctx context.Context) {
	if a.invitations != nil {
		a.invitations.DeleteExpired(ctx)
	}
}

// Invites lists all invites for an ADMIN.
func (a *AuthService) Invites(ctx context.Context, appID int32, accessToken string) ([]invites.Invite, error) {
	return a.invitations.List(ctx, appID, accessToken)
}
