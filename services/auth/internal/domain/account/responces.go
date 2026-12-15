package account

import "time"

// LoginResponse is the login response.
type LoginResponse struct {
	SessionID             string
	AccessToken           string
	AccessTokenExpiresAt  time.Time
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
	ClientAdress          string
}

// RefreshTokenResponse is the refresh token response.
type RefreshTokenResponse struct {
	AccessToken          string
	AccessTokenExpiresAt time.Time
	// RefreshToken replaces the one exchanged; empty when that one was replaced a moment ago by an
	// exchange alongside, and the client keeps what it has.
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
}

// SessionResponce is a session as listed to its user.
type SessionResponce struct {
	SessionID    string
	Country      string
	UserDevice   string
	AppName      string
	Status       int32
	CreatedAt    time.Time
	LastActivity time.Time
}
