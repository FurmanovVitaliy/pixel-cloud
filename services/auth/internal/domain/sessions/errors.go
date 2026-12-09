package sessions

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// The errors of login sessions and of the access they give.
var (
	ErrSessionRevoked   = apperror.New("auth-service", "AS-004", "session revoked or invalid")
	ErrNotAdmin         = apperror.New("auth-service", "AS-010", "the user does not have sufficient permissions to perform this operation")
	ErrAppNotFound      = apperror.New("auth-service", "AS-012", "application not found")
	ErrEmailNotVerified = apperror.New("auth-service", "AS-021", "confirm your email first")
)
