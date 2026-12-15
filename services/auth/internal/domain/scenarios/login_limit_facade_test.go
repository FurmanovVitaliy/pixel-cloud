package scenarios_test

import "github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/accounts"

// LoginLimiter counts the failed logins of each email (accounts.LoginLimiter).
type LoginLimiter = accounts.LoginLimiter

// TooManyLoginsError is the refusal of an email that met the limit (accounts.TooManyLoginsError).
type TooManyLoginsError = accounts.TooManyLoginsError

// WithLoginLimit makes Login refuse an email that failed too often (LoginLimiter).
func (a *AuthService) WithLoginLimit(limit LoginLimiter) *AuthService {
	a.loginLimit = limit
	return a
}
