package invites

import (
	"context"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Store keeps the invites, as the hashes of their codes.
type Store interface {
	CreateInvite(ctx context.Context, codeHash []byte, role int32, createdBy int64, expiresAt time.Time) (int64, error)
	Invites(ctx context.Context) ([]Invite, error)
	// RevokeInvite deletes an unused invite; another is account.ErrInviteInvalid.
	RevokeInvite(ctx context.Context, id int64) error
	DeleteExpiredInvites(ctx context.Context) (int64, error)
	// RegisterWithInvite creates the account and spends the invite at once; a code no unused,
	// unexpired invite has is account.ErrInviteInvalid.
	RegisterWithInvite(ctx context.Context, codeHash []byte, email, username, passHash string) error
}

// Admins tells whether the caller of the site is an ADMIN now.
type Admins interface {
	Admin(ctx context.Context, appID int32, accessToken string) (account.User, error)
}
