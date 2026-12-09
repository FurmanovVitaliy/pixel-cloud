package account

import (
	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
)

// ErrInternal is the err internal.
var ErrInternal = apperror.New("sso-storage", "ST-000", "storage error")

// User and app storage errors.
var (
	ErrUserNotFound         = apperror.New("sso-storage", "ST-001", "user not found")
	ErrAppNotFound          = apperror.New("sso-storage", "ST-002", "app not found")
	ErrEmailAlreadyExists   = apperror.New("sso-storage", "ST-003", "user already exists")
	ErrUsenameAlreadyExists = apperror.New("sso-storage", "ST-004", "username already exists")
	// ErrInviteInvalid means no unused, unexpired invite has the code.
	ErrInviteInvalid = apperror.New("sso-storage", "ST-009", "invite is unknown, expired or used")
)

// Session storage errors.
var (
	ErrSessionAlreadyExists = apperror.New("sso-storage", "ST-005", "session already exists")
	ErrSessionNotFound      = apperror.New("sso-storage", "ST-006", "session not found")
	ErrInvalidSessionFormat = apperror.New("sso-storage", "ST-007", "invalid session format")
	ErrAppIDNotSpecified    = apperror.New("sso-storage", "ST-008", "app_id not specified")
	// ErrEmailUnreadable means the user's sealed email does not open, as with another enc_key. The
	// user is returned with the other fields, so the owner can see and delete them.
	ErrEmailUnreadable = apperror.New("sso-storage", "ST-010", "the user's email does not open")
	// ErrSteamAlreadyLinked means another user has linked this Steam account.
	ErrSteamAlreadyLinked = apperror.New("sso-storage", "ST-011", "the Steam account is linked to another user")
	// ErrTokenNotFound means no emailed code or link of the kind works.
	ErrTokenNotFound = apperror.New("sso-storage", "ST-012", "no such emailed code or link")
)
