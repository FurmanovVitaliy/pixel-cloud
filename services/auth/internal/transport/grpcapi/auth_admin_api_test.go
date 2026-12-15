package grpcapi

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeAdmin struct {
	page    admin.Page
	blocked map[int64]bool
	deleted []int64
}

func (f *fakeAdmin) Users(_ context.Context, page admin.Page) ([]account.User, int64, error) {
	f.page = page
	return []account.User{{ID: 1, Email: "owner@example.com", Username: "owner", Role: 1, Provider: "local"}, {ID: 2, Email: "bob@example.com", IsBlocked: true}}, 2, nil
}

func (f *fakeAdmin) LoginSessions(_ context.Context, page admin.Page) ([]account.Session, int64, error) {
	f.page = page
	created, active := time.Unix(1_700_000_000, 0), time.Unix(1_700_000_600, 0)

	return []account.Session{{ID: "s-1", UserID: 2, AppName: "pixel-cloud", Device: "Firefox on Linux", Country: "DE", CreatedAt: created, UpdatedAt: &active, Status: 2}}, 0, nil
}

func (f *fakeAdmin) RevokeLoginSession(_ context.Context, id string) error {
	if id != "s-1" {
		return account.ErrUnknownSession
	}

	return nil
}

func (f *fakeAdmin) SetBlocked(_ context.Context, id int64, blocked bool) error {
	if id > 2 {
		return account.ErrUnknownUser
	}

	f.blocked[id] = blocked

	return nil
}

func (f *fakeAdmin) CreateInvite(_ context.Context, role int32) (int64, string, time.Time, error) {
	return 9, "CODE-123", time.Unix(1_700_600_000, 0), nil
}

func (f *fakeAdmin) Invites(context.Context) ([]invites.Invite, error) {
	return []invites.Invite{{ID: 9, Role: 1, CreatedAt: time.Unix(1_700_000_000, 0), ExpiresAt: time.Unix(1_700_600_000, 0)}}, nil
}

func (f *fakeAdmin) RevokeInvite(_ context.Context, id int64) error {
	if id != 9 {
		return invites.ErrInvalidInvite
	}

	return nil
}

func (f *fakeAdmin) DeleteUser(_ context.Context, id int64) error {
	if id == 1 {
		return admin.ErrLastAdmin
	}

	f.deleted = append(f.deleted, id)

	return nil
}

func newAdminAPI() (*authAdminAPI, *fakeAdmin) {
	f := &fakeAdmin{blocked: map[int64]bool{}}
	return &authAdminAPI{admin: f}, f
}

func TestAuthAdmin_Lists(t *testing.T) {
	t.Parallel()

	a, f := newAdminAPI()
	ctx := context.Background()
	users, err := a.ListUsers(ctx, &pb.ListUsersRequest{PageSize: 2, AfterId: 7})
	require.NoError(t, err)
	require.Len(t, users.Users, 2)
	assert.Equal(t, admin.Page{AfterID: 7, Size: 2}, f.page)
	assert.Equal(t, int64(2), users.GetNextAfterId())
	assert.Equal(t, &pb.User{Id: 1, Email: "owner@example.com", Username: "owner", Role: 1, Provider: "local"}, users.Users[0])
	assert.True(t, users.Users[1].Blocked)

	logins, err := a.ListLoginSessions(ctx, &pb.ListLoginSessionsRequest{AfterUserId: 2})
	require.NoError(t, err)
	assert.Equal(t, admin.Page{AfterID: 2}, f.page)
	assert.Zero(t, logins.GetNextAfterUserId())

	_, err = a.ListUsers(ctx, &pb.ListUsersRequest{PageSize: 501})
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "a page over 500 is refused")
	assert.Equal(t, &pb.LoginSession{
		Id: "s-1", UserId: 2, AppName: "pixel-cloud", Device: "Firefox on Linux", Country: "DE",
		Created: 1_700_000_000, LastActive: 1_700_000_600, Revoked: true,
	}, logins.Sessions[0])

	list, err := a.ListInvites(ctx, &pb.ListInvitesRequest{})
	require.NoError(t, err)
	assert.Equal(t, &pb.Invite{Id: 9, Role: 1, Created: 1_700_000_000, Expires: 1_700_600_000}, list.Invites[0])
}

// A session stored without updated_at still lists; its last activity is when it was created.
func TestListLoginSessions_NilUpdatedAtUsesCreated(t *testing.T) {
	t.Parallel()

	created := time.Unix(1_700_000_000, 0).UTC()
	a := &authAdminAPI{admin: sessionsWithoutUpdatedAt{created: created}}

	res, err := a.ListLoginSessions(context.Background(), &pb.ListLoginSessionsRequest{})

	require.NoError(t, err)
	require.Len(t, res.Sessions, 1)
	assert.Equal(t, created.Unix(), res.Sessions[0].Created)
	assert.Equal(t, created.Unix(), res.Sessions[0].LastActive)
}

// sessionsWithoutUpdatedAt lists one session whose UpdatedAt was never written.
type sessionsWithoutUpdatedAt struct {
	*fakeAdmin
	created time.Time
}

func (s sessionsWithoutUpdatedAt) LoginSessions(context.Context, admin.Page) ([]account.Session, int64, error) {
	return []account.Session{{ID: "old", UserID: 4, CreatedAt: s.created}}, 0, nil
}

func TestAuthAdmin_Changes(t *testing.T) {
	t.Parallel()

	a, f := newAdminAPI()
	ctx := context.Background()
	code := status.Code

	_, err := a.SetBlocked(ctx, &pb.SetBlockedRequest{UserId: 2, Blocked: true})
	require.NoError(t, err)
	assert.True(t, f.blocked[2])

	_, err = a.SetBlocked(ctx, &pb.SetBlockedRequest{UserId: 9, Blocked: true})
	assert.Equal(t, codes.NotFound, code(err))
	_, err = a.SetBlocked(ctx, &pb.SetBlockedRequest{UserId: 0})
	assert.Equal(t, codes.InvalidArgument, code(err))

	_, err = a.RevokeLoginSession(ctx, &pb.RevokeLoginSessionRequest{Id: "nope"})
	assert.Equal(t, codes.NotFound, code(err))

	created, err := a.CreateInvite(ctx, &pb.CreateInviteRequest{Role: 1})
	require.NoError(t, err)
	assert.Equal(t, &pb.CreateInviteResponse{Id: 9, Code: "CODE-123", Expires: 1_700_600_000}, created)

	_, err = a.CreateInvite(ctx, &pb.CreateInviteRequest{Role: 5})
	assert.Equal(t, codes.InvalidArgument, code(err))
	_, err = a.RevokeInvite(ctx, &pb.RevokeInviteRequest{Id: 8})
	assert.Equal(t, codes.NotFound, code(err))

	_, err = a.DeleteUser(ctx, &pb.DeleteUserRequest{UserId: 1})
	assert.Equal(t, codes.FailedPrecondition, code(err))
	_, err = a.DeleteUser(ctx, &pb.DeleteUserRequest{UserId: 2})
	require.NoError(t, err)
	assert.Equal(t, []int64{2}, f.deleted)
}

// The panel gets a code and a fixed text, never the text of the error inside.
func TestAuthAdmin_ErrorsCarryNoInnerText(t *testing.T) {
	t.Parallel()

	inner := errors.New("pq: relation users at 10.0.0.5 broke")
	// Left to the server's interceptor, which logs it and answers with a general text.
	assert.Same(t, inner, ownerAdminError(inner))

	for _, err := range []error{
		ownerAdminError(fmt.Errorf("op: %w", account.ErrUnknownUser)),
		ownerAdminError(fmt.Errorf("op: %w", admin.ErrLastAdmin)),
		valid(&pb.SetBlockedRequest{UserId: 0}),
	} {
		msg := status.Convert(err).Message()
		assert.NotContains(t, msg, ":", "message %q", msg)
	}
}

// brokenOwner fails every call.
type brokenOwner struct{}

var errBroken = errors.New("db is gone")

func (brokenOwner) Users(context.Context, admin.Page) ([]account.User, int64, error) {
	return nil, 0, errBroken
}

func (brokenOwner) LoginSessions(context.Context, admin.Page) ([]account.Session, int64, error) {
	return nil, 0, errBroken
}
func (brokenOwner) RevokeLoginSession(context.Context, string) error { return errBroken }
func (brokenOwner) SetBlocked(context.Context, int64, bool) error    { return errBroken }
func (brokenOwner) CreateInvite(context.Context, int32) (int64, string, time.Time, error) {
	return 0, "", time.Time{}, errBroken
}
func (brokenOwner) Invites(context.Context) ([]invites.Invite, error) { return nil, errBroken }
func (brokenOwner) RevokeInvite(context.Context, int64) error         { return errBroken }
func (brokenOwner) DeleteUser(context.Context, int64) error           { return errBroken }

// A failure the panel cannot act on goes back as it is, for the server's interceptor to log and
// answer Internal; a request that does not validate is refused before the service.
func TestAuthAdmin_FailuresAndInvalidRequests(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	broken := &authAdminAPI{admin: brokenOwner{}}

	for name, call := range map[string]func() error{
		"ListUsers":         func() error { _, err := broken.ListUsers(ctx, &pb.ListUsersRequest{}); return err },
		"ListLoginSessions": func() error { _, err := broken.ListLoginSessions(ctx, &pb.ListLoginSessionsRequest{}); return err },
		"RevokeLoginSession": func() error {
			_, err := broken.RevokeLoginSession(ctx, &pb.RevokeLoginSessionRequest{Id: "s"})
			return err
		},
		"CreateInvite": func() error { _, err := broken.CreateInvite(ctx, &pb.CreateInviteRequest{}); return err },
		"ListInvites":  func() error { _, err := broken.ListInvites(ctx, &pb.ListInvitesRequest{}); return err },
		"RevokeInvite": func() error { _, err := broken.RevokeInvite(ctx, &pb.RevokeInviteRequest{Id: 1}); return err },
		"DeleteUser":   func() error { _, err := broken.DeleteUser(ctx, &pb.DeleteUserRequest{UserId: 1}); return err },
	} {
		require.ErrorIs(t, call(), errBroken, name)
	}

	for name, call := range map[string]func() error{
		"ListUsers": func() error { _, err := broken.ListUsers(ctx, &pb.ListUsersRequest{PageSize: -1}); return err },
		"ListLoginSessions": func() error {
			_, err := broken.ListLoginSessions(ctx, &pb.ListLoginSessionsRequest{PageSize: -1})
			return err
		},
		"RevokeLoginSession": func() error { _, err := broken.RevokeLoginSession(ctx, &pb.RevokeLoginSessionRequest{}); return err },
		"SetBlocked":         func() error { _, err := broken.SetBlocked(ctx, &pb.SetBlockedRequest{}); return err },
		"CreateInvite":       func() error { _, err := broken.CreateInvite(ctx, &pb.CreateInviteRequest{Role: 9}); return err },
		"RevokeInvite":       func() error { _, err := broken.RevokeInvite(ctx, &pb.RevokeInviteRequest{}); return err },
		"DeleteUser":         func() error { _, err := broken.DeleteUser(ctx, &pb.DeleteUserRequest{}); return err },
	} {
		assert.Equal(t, codes.InvalidArgument, status.Code(call()), name)
	}
}
