// Package authadmin is the gRPC client adapter for auth's admin API over mTLS/SSH forward.
//
// Boundaries: paginates and translates protobuf admin responses into owner types; dialing lives in ownerdir.
// Invariants: uses AuthAdmin port 44049 and socket auth-admin.sock unless devAddr is set in settings.
// Errors: returns gRPC or dial errors directly.
// Concurrency: safe for concurrent RPC calls; Close shuts down the underlying gRPC connection and SSH forward.
package authadmin

import (
	"context"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
)

const (
	authAdminPort = 44049
	pageSize      = 200
)

// User is an account; the email is shown to the owner here only.
type User struct {
	ID       int64
	Email    string
	Username string
	Role     int32
	Blocked  bool
	Provider string
}

// LoginSession is a login of a user on a device.
type LoginSession struct {
	ID         string
	UserID     int64
	AppName    string
	Device     string
	Country    string
	Created    time.Time
	LastActive time.Time
	Revoked    bool
}

// Invite is an admin-created code that grants a role to a new user.
type Invite struct {
	ID      int64
	Role    int32
	Created time.Time
	Expires time.Time
}

// CreatedInvite carries the code once: auth keeps only its hash.
type CreatedInvite struct {
	ID      int64
	Code    string
	Expires time.Time
}

// Client is auth's admin API client.
type Client struct {
	ownerdir.AdminConn
	client pb.AuthAdminClient
}

// Dial connects to auth's admin listener via d.
func Dial(_ context.Context, d *ownerdir.Dir) (*Client, error) {
	settings, err := d.Settings()
	if err != nil {
		return nil, err
	}

	c, err := d.DialAdmin(authAdminPort, settings.AuthAdmin, "auth-admin.sock")
	if err != nil {
		return nil, err
	}

	return &Client{AdminConn: c, client: pb.NewAuthAdminClient(c.Conn)}, nil
}

// Users lists all accounts, a page at a time.
func (a *Client) Users(ctx context.Context) ([]User, error) {
	var users []User

	for after := int64(0); ; {
		res, err := a.client.ListUsers(ctx, &pb.ListUsersRequest{PageSize: pageSize, AfterId: after})
		if err != nil {
			return nil, err
		}

		for _, u := range res.GetUsers() {
			users = append(users, User{ID: u.GetId(), Email: u.GetEmail(), Username: u.GetUsername(), Role: u.GetRole(), Blocked: u.GetBlocked(), Provider: u.GetProvider()})
		}

		if after = res.GetNextAfterId(); after == 0 {
			return users, nil
		}
	}
}

// LoginSessions lists all active and revoked logins, a page of users at a time.
func (a *Client) LoginSessions(ctx context.Context) ([]LoginSession, error) {
	var sessions []LoginSession

	for after := int64(0); ; {
		res, err := a.client.ListLoginSessions(ctx, &pb.ListLoginSessionsRequest{PageSize: pageSize, AfterUserId: after})
		if err != nil {
			return nil, err
		}

		for _, s := range res.GetSessions() {
			sessions = append(sessions, LoginSession{
				ID: s.GetId(), UserID: s.GetUserId(), AppName: s.GetAppName(), Device: s.GetDevice(),
				Country: s.GetCountry(), Created: time.Unix(s.GetCreated(), 0), LastActive: time.Unix(s.GetLastActive(), 0), Revoked: s.GetRevoked(),
			})
		}

		if after = res.GetNextAfterUserId(); after == 0 {
			return sessions, nil
		}
	}
}

// RevokeLoginSession revokes a login by its ID.
func (a *Client) RevokeLoginSession(ctx context.Context, id string) error {
	_, err := a.client.RevokeLoginSession(ctx, &pb.RevokeLoginSessionRequest{Id: id})
	return err
}

// SetBlocked blocks or unblocks a user by ID.
func (a *Client) SetBlocked(ctx context.Context, userID int64, blocked bool) error {
	_, err := a.client.SetBlocked(ctx, &pb.SetBlockedRequest{UserId: userID, Blocked: blocked})
	return err
}

// CreateInvite mints a new invite code for the given role.
func (a *Client) CreateInvite(ctx context.Context, role int32) (CreatedInvite, error) {
	res, err := a.client.CreateInvite(ctx, &pb.CreateInviteRequest{Role: role})
	if err != nil {
		return CreatedInvite{}, err
	}

	return CreatedInvite{ID: res.GetId(), Code: res.GetCode(), Expires: time.Unix(res.GetExpires(), 0)}, nil
}

// Invites lists all outstanding invite codes.
func (a *Client) Invites(ctx context.Context) ([]Invite, error) {
	res, err := a.client.ListInvites(ctx, &pb.ListInvitesRequest{})
	if err != nil {
		return nil, err
	}

	var invites []Invite
	for _, i := range res.GetInvites() {
		invites = append(invites, Invite{ID: i.GetId(), Role: i.GetRole(), Created: time.Unix(i.GetCreated(), 0), Expires: time.Unix(i.GetExpires(), 0)})
	}

	return invites, nil
}

// RevokeInvite cancels an invite by its ID.
func (a *Client) RevokeInvite(ctx context.Context, id int64) error {
	_, err := a.client.RevokeInvite(ctx, &pb.RevokeInviteRequest{Id: id})
	return err
}

// DeleteUser ends the user's logins and deletes the account.
func (a *Client) DeleteUser(ctx context.Context, userID int64) error {
	_, err := a.client.DeleteUser(ctx, &pb.DeleteUserRequest{UserId: userID})
	return err
}
