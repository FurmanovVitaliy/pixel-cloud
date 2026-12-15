package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
)

// ErrLastAdmin means the account is the only ADMIN; deleting it would leave nobody to invite.
var ErrLastAdmin = apperror.New("auth-service", "AS-020", "the last ADMIN is not deleted")

// Users is what the owner's view needs of the users.
type Users interface {
	Users(ctx context.Context) ([]account.User, error)
	// UsersAfter is a page of users: no more than limit, with ids above afterID, by id.
	UsersAfter(ctx context.Context, afterID int64, limit int) ([]account.User, error)
	UserByID(ctx context.Context, userID int64) (account.User, error)
	Update(ctx context.Context, userID int64, email, username, passHash, avatarURL *string, isBlocked *bool) error
	Delete(ctx context.Context, id int64) error
}

// Service is the owner's view of auth. Its listener takes only the owner's
// panel, so it asks for no access token. It logs users by id, never by email.
type Service struct {
	log      *slog.Logger
	users    Users
	sessions Sessions
	invites  Invites
}

// New is the owner's view over the stores.
func New(log *slog.Logger, users Users, sessions Sessions, invitations Invites) *Service {
	return &Service{log: log.With(slog.String("component", "admin")), users: users, sessions: sessions, invites: invitations}
}

// Sessions is what the owner's view needs of the login sessions: every user's, and ending any.
type Sessions interface {
	GetByParam(ctx context.Context, key account.SessionKey) ([]account.Session, error)
	GetBySessionID(ctx context.Context, sessionID string) (account.Session, error)
	Revoke(ctx context.Context, sessionID string) error
}

// Invites makes, lists and revokes the invites for the owner.
type Invites interface {
	CreateByOwner(ctx context.Context, role int32) (id int64, code string, expiresAt time.Time, err error)
	ListByOwner(ctx context.Context) ([]invites.Invite, error)
	RevokeByOwner(ctx context.Context, id int64) error
}

// DefaultPageSize is the page a request names no size of.
const DefaultPageSize = 100

// Page names a page of users: after the user AfterID (0: from the first), no more than Size (0:
// DefaultPageSize).
type Page struct {
	AfterID int64
	Size    int
}

// Users is a page of users by id, and the AfterID of the next page; 0 when this one is the last.
func (a *Service) Users(ctx context.Context, page Page) ([]account.User, int64, error) {
	size := page.Size
	if size <= 0 {
		size = DefaultPageSize
	}

	// One more than the page tells whether another page follows.
	users, err := a.users.UsersAfter(ctx, page.AfterID, size+1)
	if err != nil {
		return nil, 0, err
	}

	if len(users) <= size {
		return users, 0, nil
	}

	users = users[:size]

	return users, users[size-1].ID, nil
}

// LoginSessions are the login sessions of a page of users, revoked ones included while they last,
// and the AfterID of the next page.
func (a *Service) LoginSessions(ctx context.Context, page Page) ([]account.Session, int64, error) {
	users, next, err := a.Users(ctx, page)
	if err != nil {
		return nil, 0, err
	}

	var all []account.Session

	for i := range users {
		list, err := a.sessions.GetByParam(ctx, account.SessionKey{UserID: users[i].ID})
		if err != nil {
			return nil, 0, err
		}

		all = append(all, list...)
	}

	return all, next, nil
}

// RevokeLoginSession ends any user's login session.
func (a *Service) RevokeLoginSession(ctx context.Context, sessionID string) error {
	if _, err := a.sessions.GetBySessionID(ctx, sessionID); err != nil {
		if errors.Is(err, account.ErrSessionNotFound) {
			return account.ErrUnknownSession
		}

		return err
	}

	if err := a.sessions.Revoke(ctx, sessionID); err != nil {
		return err
	}

	a.log.InfoContext(ctx, "login session revoked by the owner")

	return nil
}

func (a *Service) user(ctx context.Context, userID int64) (account.User, error) {
	user, err := a.users.UserByID(ctx, userID)
	if errors.Is(err, account.ErrUserNotFound) {
		return account.User{}, account.ErrUnknownUser
	}
	// The owner acts on the user by id; an email that does not open stops no one.
	if errors.Is(err, account.ErrEmailUnreadable) {
		return user, nil
	}

	return user, err
}

// endSessions revokes the user's live login sessions: the hub stops their game within its next
// check.
func (a *Service) endSessions(ctx context.Context, userID int64) error {
	list, err := a.sessions.GetByParam(ctx, account.SessionKey{UserID: userID})
	if err != nil {
		return err
	}

	for i := range list {
		s := &list[i]
		if s.Status != 0 {
			continue
		}

		if err := a.sessions.Revoke(ctx, s.ID); err != nil {
			return err
		}
	}

	return nil
}

// SetBlocked blocks a user, ending their login sessions, or lets them log in again.
func (a *Service) SetBlocked(ctx context.Context, userID int64, blocked bool) error {
	if _, err := a.user(ctx, userID); err != nil {
		return err
	}

	if err := a.users.Update(ctx, userID, nil, nil, nil, nil, &blocked); err != nil {
		return err
	}

	if blocked {
		if err := a.endSessions(ctx, userID); err != nil {
			return fmt.Errorf("the user is blocked, but their sessions did not all end: %w", err)
		}
	}

	a.log.InfoContext(ctx, "user block changed", slog.Int64("user_id", userID), slog.Bool("blocked", blocked))

	return nil
}

// CreateInvite makes an invite for role and returns its code, which auth does not keep.
func (a *Service) CreateInvite(ctx context.Context, role int32) (id int64, code string, expiresAt time.Time, err error) {
	return a.invites.CreateByOwner(ctx, role)
}

// Invites lists the invites.
func (a *Service) Invites(ctx context.Context) ([]invites.Invite, error) {
	return a.invites.ListByOwner(ctx)
}

// RevokeInvite revokes the invite with the id.
func (a *Service) RevokeInvite(ctx context.Context, id int64) error {
	return a.invites.RevokeByOwner(ctx, id)
}

// DeleteUser ends the user's login sessions and deletes the account, as the invite command's
// -delete does; the player's copy in the hub is the hub's to delete. The last ADMIN who can
// log in stays.
func (a *Service) DeleteUser(ctx context.Context, userID int64) error {
	user, err := a.user(ctx, userID)
	if err != nil {
		return err
	}

	if user.Role == account.RoleAdmin {
		users, err := a.users.Users(ctx)
		if err != nil {
			return err
		}
		// Another ADMIN who can log in stays; the user is blocked by now.
		others := 0

		for i := range users {
			u := &users[i]
			if u.Role == account.RoleAdmin && !u.IsBlocked && u.ID != userID {
				others++
			}
		}

		if others == 0 {
			return ErrLastAdmin
		}
	}

	if err := a.endSessions(ctx, userID); err != nil {
		return err
	}

	if err := a.users.Delete(ctx, userID); err != nil {
		return err
	}

	a.log.InfoContext(ctx, "user deleted by the owner", slog.Int64("user_id", userID))

	return nil
}
