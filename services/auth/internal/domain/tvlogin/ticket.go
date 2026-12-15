package tvlogin

import "time"

// Ticket is one sign-in the TV app is waiting on. The device code is the secret the
// TV polls with; the user code is what the phone confirms. Tokens stay here until the phone
// finishes, and the poll keeps returning them until ExpiresAt. ClientIP is the TV's address,
// kept only for this ticket so the session can be named from it; the session itself stores
// the country, not the address.
type Ticket struct {
	AppID          int32     `json:"appId"`
	PublicKey      string    `json:"publicKey"`
	UserCode       string    `json:"userCode"`
	DeviceCode     string    `json:"deviceCode"`
	ClientIP       string    `json:"clientIp,omitempty"`
	UserID         int64     `json:"userId,omitempty"`
	SessionID      string    `json:"sessionId,omitempty"`
	Email          string    `json:"email,omitempty"`
	AccessToken    string    `json:"accessToken,omitempty"`
	RefreshToken   string    `json:"refreshToken,omitempty"`
	AccessExpires  time.Time `json:"accessExpires"`
	RefreshExpires time.Time `json:"refreshExpires"`
	DeviceID       string    `json:"deviceId,omitempty"`
	Ready          bool      `json:"ready,omitempty"`
	ExpiresAt      time.Time `json:"expiresAt"`
}

// PollResult is what the TV learns by its device code. Pending carries no tokens.
type PollResult struct {
	Status         string
	SessionID      string
	Email          string
	DeviceID       string
	AccessToken    string
	RefreshToken   string
	AccessExpires  time.Time
	RefreshExpires time.Time
}
