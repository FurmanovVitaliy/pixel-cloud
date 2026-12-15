package steam

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// The errors of linking a Steam account.
var (
	ErrNotConfigured = apperror.New("auth-service", "AS-015", "linking a Steam account is not configured")
	ErrLinkExpired   = apperror.New("auth-service", "AS-016", "the Steam link expired or was started by another user")
	ErrNotConfirmed  = apperror.New("auth-service", "AS-017", "Steam did not confirm the account")
	ErrAlreadyLinked = apperror.New("auth-service", "AS-018", "the Steam account is linked to another user")
)
