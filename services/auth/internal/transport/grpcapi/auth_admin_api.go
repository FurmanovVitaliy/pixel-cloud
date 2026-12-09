package grpcapi

import (
	"context"
	"errors"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Owner is what AuthAdmin, the owner's panel, asks of auth (domain/admin).
type Owner interface {
	Users(ctx context.Context, page admin.Page) ([]account.User, int64, error)
	LoginSessions(ctx context.Context, page admin.Page) ([]account.Session, int64, error)
	RevokeLoginSession(ctx context.Context, sessionID string) error
	SetBlocked(ctx context.Context, userID int64, blocked bool) error
	CreateInvite(ctx context.Context, role int32) (int64, string, time.Time, error)
	Invites(ctx context.Context) ([]invites.Invite, error)
	RevokeInvite(ctx context.Context, id int64) error
	DeleteUser(ctx context.Context, userID int64) error
}

// authAdminAPI is the owner's panel's view of auth. Its listener takes only the
// panel's certificate, so it trusts its caller.
type authAdminAPI struct {
	pb.UnimplementedAuthAdminServer
	admin Owner
}

// NewAdmin creates the auth admin gRPC API.
func NewAdmin(owner Owner) *authAdminAPI { return &authAdminAPI{admin: owner} } //nolint:revive // unexported-return: the app serves it as a grpcapp.ApiGRPC

func (a *authAdminAPI) Register(server *grpc.Server) { pb.RegisterAuthAdminServer(server, a) }

// ownerAdminError gives the panel a code it can tell apart, with a fixed text. Anything else goes
// back as it is: the server's apperror interceptor logs it and answers Internal with a general text.
func ownerAdminError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, account.ErrUnknownUser), errors.Is(err, account.ErrUnknownSession), errors.Is(err, invites.ErrInvalidInvite):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, admin.ErrLastAdmin):
		return status.Error(codes.FailedPrecondition, "the last ADMIN is not deleted")
	}

	return err
}

type validator interface{ Validate() error }

func valid(req validator) error {
	if err := req.Validate(); err != nil {
		return status.Error(codes.InvalidArgument, "invalid request")
	}

	return nil
}

func (a *authAdminAPI) ListUsers(ctx context.Context, req *pb.ListUsersRequest) (*pb.ListUsersResponse, error) {
	if err := valid(req); err != nil {
		return nil, err
	}

	users, next, err := a.admin.Users(ctx, admin.Page{AfterID: req.GetAfterId(), Size: int(req.GetPageSize())})
	if err != nil {
		return nil, ownerAdminError(err)
	}

	res := &pb.ListUsersResponse{NextAfterId: next}

	for i := range users {
		u := &users[i]
		res.Users = append(res.Users, &pb.User{Id: u.ID, Email: u.Email, Username: u.Username, Role: u.Role, Blocked: u.IsBlocked, Provider: u.Provider})
	}

	return res, nil
}

func (a *authAdminAPI) ListLoginSessions(ctx context.Context, req *pb.ListLoginSessionsRequest) (*pb.ListLoginSessionsResponse, error) {
	if err := valid(req); err != nil {
		return nil, err
	}

	sessions, next, err := a.admin.LoginSessions(ctx, admin.Page{AfterID: req.GetAfterUserId(), Size: int(req.GetPageSize())})
	if err != nil {
		return nil, ownerAdminError(err)
	}

	res := &pb.ListLoginSessionsResponse{NextAfterUserId: next}

	for i := range sessions {
		s := &sessions[i]
		// Sessions written by older versions may lack updated_at.
		active := s.CreatedAt
		if s.UpdatedAt != nil {
			active = *s.UpdatedAt
		}

		res.Sessions = append(res.Sessions, &pb.LoginSession{
			Id: s.ID, UserId: s.UserID, AppName: s.AppName, Device: s.Device, Country: s.Country,
			Created: s.CreatedAt.Unix(), LastActive: active.Unix(), Revoked: s.Status != 0,
		})
	}

	return res, nil
}

func (a *authAdminAPI) RevokeLoginSession(ctx context.Context, req *pb.RevokeLoginSessionRequest) (*pb.RevokeLoginSessionResponse, error) {
	if err := valid(req); err != nil {
		return nil, err
	}

	return &pb.RevokeLoginSessionResponse{}, ownerAdminError(a.admin.RevokeLoginSession(ctx, req.GetId()))
}

func (a *authAdminAPI) SetBlocked(ctx context.Context, req *pb.SetBlockedRequest) (*pb.SetBlockedResponse, error) {
	if err := valid(req); err != nil {
		return nil, err
	}

	return &pb.SetBlockedResponse{}, ownerAdminError(a.admin.SetBlocked(ctx, req.GetUserId(), req.GetBlocked()))
}

func (a *authAdminAPI) CreateInvite(ctx context.Context, req *pb.CreateInviteRequest) (*pb.CreateInviteResponse, error) {
	if err := valid(req); err != nil {
		return nil, err
	}

	id, code, expires, err := a.admin.CreateInvite(ctx, req.GetRole())
	if err != nil {
		return nil, ownerAdminError(err)
	}

	return &pb.CreateInviteResponse{Id: id, Code: code, Expires: expires.Unix()}, nil
}

func (a *authAdminAPI) ListInvites(ctx context.Context, _ *pb.ListInvitesRequest) (*pb.ListInvitesResponse, error) {
	list, err := a.admin.Invites(ctx)
	if err != nil {
		return nil, ownerAdminError(err)
	}

	res := &pb.ListInvitesResponse{}
	for _, i := range list {
		res.Invites = append(res.Invites, &pb.Invite{Id: i.ID, Role: i.Role, Created: i.CreatedAt.Unix(), Expires: i.ExpiresAt.Unix()})
	}

	return res, nil
}

func (a *authAdminAPI) RevokeInvite(ctx context.Context, req *pb.RevokeInviteRequest) (*pb.RevokeInviteResponse, error) {
	if err := valid(req); err != nil {
		return nil, err
	}

	return &pb.RevokeInviteResponse{}, ownerAdminError(a.admin.RevokeInvite(ctx, req.GetId()))
}

func (a *authAdminAPI) DeleteUser(ctx context.Context, req *pb.DeleteUserRequest) (*pb.DeleteUserResponse, error) {
	if err := valid(req); err != nil {
		return nil, err
	}

	return &pb.DeleteUserResponse{}, ownerAdminError(a.admin.DeleteUser(ctx, req.GetUserId()))
}
