package account

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// The errors about an account that more than one feature answers with.
var (
	ErrInvalidCredentials = apperror.New("auth-service", "AS-002", "invalid credentials")
	ErrUserBlocked        = apperror.New("auth-service", "AS-003", "the user account has been blocked by the administration")
	ErrUnknownUser        = apperror.New("auth-service", "AS-007", "user not found")
	// ErrUnknownSession is a login session the caller has no such of.
	ErrUnknownSession = apperror.New("auth-service", "AS-005", "session not found")
	// ErrInvalidToken is a token or a state that does not verify, or is no longer known.
	ErrInvalidToken = apperror.New("auth-service", "AS-006", "invalid token, please log in again")
)

// Providers: how an account was made.
const (
	// ProviderLocal is an account with a password of its own.
	ProviderLocal = "local"
)

// RoleAdmin is the role of the owner's accounts; 0 is a player's.
const RoleAdmin int32 = 1
