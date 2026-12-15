package account

import "time"

// Session is the session.
type Session struct {
	ID      string `json:"id"`
	UserID  int64  `json:"uid"`
	AppID   int32  `json:"aid"`
	AppName string `json:"app_name"`
	// Device and Country are what the session list shows: the IP address and the user agent
	// they come from are not kept.
	Device        string     `json:"device"`
	Country       string     `json:"country"`
	RefreshToken  string     `json:"refresh_token"`
	RefreshSecret string     `json:"refresh_secret"`
	Status        int32      `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at"`
}

// OAuthSession is what a login or a link through an OAuth provider keeps under its state until
// the provider's answer. It is read once: taking it deletes it.
type OAuthSession struct {
	Session string `json:"session"`
	AppID   int32  `json:"app_id"`
}

// SessionKey is the session key.
type SessionKey struct {
	AppID     int32
	UserID    int64
	SessionID string
}

// RefreshRotation is what exchanging a refresh token did to it.
type RefreshRotation int

const (
	// RefreshReused is a token neither the session's current one nor one just replaced: an old
	// token used again, so someone else holds the session's tokens.
	RefreshReused RefreshRotation = iota
	// RefreshRotated is the current token, now replaced.
	RefreshRotated
	// RefreshGrace is a token replaced a moment ago, by an exchange running alongside.
	RefreshGrace
)
