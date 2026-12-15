package mailing

import "time"

// The kinds of emailed tokens.
const (
	// TokenVerify is the code that confirms the email.
	TokenVerify = "verify"
	// TokenReset is the link that resets the password.
	TokenReset = "reset"
)

// Token is a code or link sent by email; only its hash is kept.
type Token struct {
	UserID    int64
	Hash      []byte
	CreatedAt time.Time
	ExpiresAt time.Time
	Attempts  int
}
