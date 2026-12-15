package invites

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Service makes, lists and revokes the invites accounts are created with, for an ADMIN on the
// site and for the owner's panel, and creates the account an invite is used for.
type Service struct {
	log    *slog.Logger
	store  Store
	admins Admins
}

// New is the service over the store.
func New(log *slog.Logger, store Store, admins Admins) *Service {
	return &Service{log: log.With(slog.String("component", "invites")), store: store, admins: admins}
}

// Create makes a one-time invite to an account with the USER role. Only an ADMIN may make one;
// the code is returned once and stored only as a hash.
func (s *Service) Create(ctx context.Context, appID int32, accessToken string) (id int64, code string, expiresAt time.Time, err error) {
	admin, err := s.admins.Admin(ctx, appID, accessToken)
	if err != nil {
		return 0, "", time.Time{}, err
	}

	id, code, expiresAt, err = s.create(ctx, 0, admin.ID)
	if err != nil {
		return 0, "", time.Time{}, err
	}

	s.log.InfoContext(ctx, "invite created", slog.Int64("created_by", admin.ID))

	return id, code, expiresAt, nil
}

// Revoke deletes an invite nobody has used yet; ADMIN only.
func (s *Service) Revoke(ctx context.Context, appID int32, accessToken string, id int64) error {
	admin, err := s.admins.Admin(ctx, appID, accessToken)
	if err != nil {
		return err
	}

	if err := s.revoke(ctx, id); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "invite revoked by an admin", slog.Int64("admin_id", admin.ID), slog.Int64("invite_id", id))

	return nil
}

// List lists all invites for an ADMIN.
func (s *Service) List(ctx context.Context, appID int32, accessToken string) ([]Invite, error) {
	if _, err := s.admins.Admin(ctx, appID, accessToken); err != nil {
		return nil, err
	}

	invites, err := s.store.Invites(ctx)
	if err != nil {
		return nil, fmt.Errorf("invites.List: %w", err)
	}

	return invites, nil
}

// CreateByOwner makes an invite for role from the owner's panel and returns its code, which
// auth does not keep.
func (s *Service) CreateByOwner(ctx context.Context, role int32) (id int64, code string, expiresAt time.Time, err error) {
	if role != 0 && role != account.RoleAdmin {
		return 0, "", time.Time{}, fmt.Errorf("no role %d", role)
	}

	id, code, expiresAt, err = s.create(ctx, role, 0)
	if err != nil {
		return 0, "", time.Time{}, err
	}

	s.log.InfoContext(ctx, "invite created by the owner", slog.Int64("invite_id", id))

	return id, code, expiresAt, nil
}

// RevokeByOwner revokes the invite with the id from the owner's panel.
func (s *Service) RevokeByOwner(ctx context.Context, id int64) error {
	if err := s.revoke(ctx, id); err != nil {
		return err
	}

	s.log.InfoContext(ctx, "invite revoked by the owner", slog.Int64("invite_id", id))

	return nil
}

// ListByOwner lists the invites for the owner's panel.
func (s *Service) ListByOwner(ctx context.Context) ([]Invite, error) {
	return s.store.Invites(ctx)
}

// Register creates the account with the invite of the code and spends the invite.
func (s *Service) Register(ctx context.Context, code, email, username, passHash string) error {
	err := s.store.RegisterWithInvite(ctx, Hash(code), email, username, passHash)
	if errors.Is(err, account.ErrInviteInvalid) {
		return ErrInvalidInvite
	}

	return err
}

// DeleteExpired removes the invites that expired unused. Failures are only logged: the sweep is
// housekeeping and runs again with the next invite or start.
func (s *Service) DeleteExpired(ctx context.Context) {
	n, err := s.store.DeleteExpiredInvites(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "failed to delete expired invites", slog.Any("error", err))
		return
	}

	if n > 0 {
		s.log.InfoContext(ctx, "expired invites deleted", slog.Int64("count", n))
	}
}

// create sweeps the expired invites, as they only clutter the table, and keeps a new one.
func (s *Service) create(ctx context.Context, role int32, createdBy int64) (int64, string, time.Time, error) {
	s.DeleteExpired(ctx)

	code, hash, err := NewCode()
	if err != nil { //coverage:ignore crypto/rand does not fail
		return 0, "", time.Time{}, fmt.Errorf("invites.create: %w", err)
	}

	expiresAt := time.Now().Add(TTL)

	id, err := s.store.CreateInvite(ctx, hash, role, createdBy, expiresAt)
	if err != nil {
		return 0, "", time.Time{}, fmt.Errorf("invites.create: %w", err)
	}

	return id, code, expiresAt, nil
}

// revoke deletes an unused invite.
func (s *Service) revoke(ctx context.Context, id int64) error {
	err := s.store.RevokeInvite(ctx, id)
	if errors.Is(err, account.ErrInviteInvalid) {
		return ErrInvalidInvite
	}

	if err != nil {
		return fmt.Errorf("invites.revoke: %w", err)
	}

	return nil
}
