package grpcapi

import (
	"context"
	"errors"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/enroll"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
)

// hubEnrollAPI lets a station come from the account page. Enroll and EnrollStatus
// take no login: the station is not in the tunnel yet, and the code or its token is what it
// holds.
type hubEnrollAPI struct {
	pb.UnimplementedStationEnrollmentServer
	play   *play.Service
	enroll *enroll.Service
}

// NewHubEnrollAPI creates the station enrollment api.
func NewHubEnrollAPI(playSvc *play.Service, service *enroll.Service) ServerAPI {
	return &hubEnrollAPI{play: playSvc, enroll: service}
}

func (a *hubEnrollAPI) Register(server *grpc.Server) {
	pb.RegisterStationEnrollmentServer(server, a)
}

func (a *hubEnrollAPI) CreateInstallCode(ctx context.Context, _ *pb.CreateInstallCodeRequest) (*pb.CreateInstallCodeResponse, error) {
	player, err := a.play.VerifyPlayer(ctx, playerCredentials(ctx))
	if err != nil {
		if refused := authError(err); refused != nil {
			return nil, refused
		}

		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	text, expires, err := a.enroll.CreateCode(ctx, player.UserID, player.Username)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.CreateInstallCodeResponse{Code: text, ExpiresAt: expires.Unix()}, nil
}

func (a *hubEnrollAPI) Enroll(ctx context.Context, req *pb.EnrollRequest) (*pb.EnrollResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	keys := enroll.Keys{WireGuard: req.GetWireguardKey(), Identity: req.GetIdentityKey(), DTLSFingerprint: req.GetDtlsFingerprint()}
	if err := a.enroll.Enroll(ctx, req.GetCode(), req.GetName(), keys, req.GetToken(), playerIP(ctx)); err != nil {
		return nil, enrollGRPCError(err)
	}

	return &pb.EnrollResponse{}, nil
}

func (a *hubEnrollAPI) EnrollStatus(ctx context.Context, req *pb.EnrollStatusRequest) (*pb.EnrollStatusResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	st, err := a.enroll.Status(ctx, req.GetToken())
	if err != nil {
		return nil, enrollGRPCError(err)
	}

	res := &pb.EnrollStatusResponse{}

	switch st.State {
	case enroll.StateAccepted:
		res.State = pb.EnrollState_ENROLL_STATE_ACCEPTED
		if t := st.Tunnel; t != nil {
			res.Tunnel = &pb.StationTunnel{
				Address: t.Address, Endpoint: t.Endpoint, ServerKey: t.ServerKey,
				HubTarget: t.HubTarget, HubCa: t.HubCA, Image: t.Image,
			}
		}
	case enroll.StateBanned:
		res.State = pb.EnrollState_ENROLL_STATE_BANNED
	default:
		res.State = pb.EnrollState_ENROLL_STATE_PENDING
	}

	return res, nil
}

func enrollGRPCError(err error) error {
	switch {
	case errors.Is(err, enroll.ErrBadCode):
		return ErrBadInstallCode
	case errors.Is(err, enroll.ErrNameTaken):
		return ErrEnrollNameTaken
	case errors.Is(err, enroll.ErrUnknown):
		return ErrEnrollUnknown
	case errors.Is(err, enroll.ErrNotPending):
		return ErrEnrollNotPending
	case errors.Is(err, enroll.ErrNotAccepted):
		return ErrEnrollNotAccepted
	case errors.Is(err, enroll.ErrNotBanned):
		return ErrEnrollNotBanned
	default:
		return ErrInternal.WithGRPCCode(codes.Internal)
	}
}
