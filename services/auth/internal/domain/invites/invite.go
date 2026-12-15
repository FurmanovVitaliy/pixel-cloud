package invites

import "time"

// Invite is an invite as its creator sees it; the code itself is never stored.
type Invite struct {
	ID        int64
	Role      int32
	CreatedAt time.Time
	ExpiresAt time.Time
}
