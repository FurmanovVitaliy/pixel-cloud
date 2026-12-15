package account

import "time"

// User is the user.
type User struct {
	ID        int64
	Email     string
	Username  string
	PassHash  []byte
	Provider  string
	CreatedAT time.Time
	Avatar    string
	Role      int32
	IsBlocked bool
	// SteamID is the user's linked Steam account (SteamID64); 0 when none is linked.
	SteamID uint64
	// SteamAvatar is the linked Steam account's avatar, asked of Steam as the user is shown, never
	// stored; empty without one.
	SteamAvatar string
	// PasswordDerived: PassHash is of the value the browser derives from the password, not of the
	// password itself.
	PasswordDerived bool
	// EmailVerified: the player has confirmed the email with an emailed code.
	EmailVerified bool
}

// ShownAvatar is the avatar the site shows: Steam's before the OAuth provider's.
func (u User) ShownAvatar() string {
	if u.SteamAvatar != "" {
		return u.SteamAvatar
	}

	return u.Avatar
}

// EmailConfirmed says the account need not confirm its email: it has, or it has no password of its
// own (OAuth, Steam).
func (u User) EmailConfirmed() bool {
	return u.EmailVerified || u.Provider != "local"
}
