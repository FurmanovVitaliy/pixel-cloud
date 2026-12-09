package grpcapi

import (
	"context"
	"errors"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/enroll"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/reports"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
)

// adminPlay is what HubAdmin asks of the play domain.
type adminPlay interface {
	AdminStations(ctx context.Context) ([]play.AdminStationDTO, error)
	AdminPlaySessions(ctx context.Context) []play.AdminPlaySessionDTO
	AdminStopPlaySession(ctx context.Context, sessionID string) error
	AdminForgetSaves(ctx context.Context, userID int64) error
	AdminRestoreSaves(ctx context.Context, userID int64, restore func() error) error
}

// stationDisconnector disconnects a banned station.
type stationDisconnector interface {
	DisconnectStation(ctx context.Context, stationID string) error
}

// hubAdminAPI is the owner's panel's view of the hub. Its listener takes only the
// panel's certificate, so it trusts its caller.
type hubAdminAPI struct {
	pb.UnimplementedHubAdminServer
	play     adminPlay
	stations stationDisconnector
	saves    *saves.Store
	enroll   *enroll.Service
	// reports are the stations' reports of failed sessions; nil lists none.
	reports *reports.Store
}

// NewHubAdminAPI creates a hub admin api.
// reported are the stations' reports of failed sessions; nil lists none.
func NewHubAdminAPI(playSvc adminPlay, stationSvc stationDisconnector, store *saves.Store, enrolled *enroll.Service, reported *reports.Store) ServerAPI {
	return &hubAdminAPI{play: playSvc, stations: stationSvc, saves: store, enroll: enrolled, reports: reported}
}

func (h *hubAdminAPI) Register(server *grpc.Server) {
	pb.RegisterHubAdminServer(server, h)
}

func (h *hubAdminAPI) ListStations(ctx context.Context, _ *pb.ListStationsRequest) (*pb.ListStationsResponse, error) {
	stations, err := h.play.AdminStations(ctx)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	res := &pb.ListStationsResponse{}

	for i := range stations {
		s := &stations[i]
		res.Stations = append(res.Stations, &pb.Station{
			Name: s.Name, Address: s.Address, ConnectedSince: s.ConnectedSince.Unix(),
			Cpu: s.Load.CPU, Memory: s.Load.RAM, Gpu: s.Load.GPU, Network: s.Load.NET,
			PlayerSlots: s.Load.PlayerSlots, Games: uint32(s.Games), //nolint:gosec // G115: a game count fits uint32
			Available: s.Available, Connected: s.Connected,
			Versions: s.Health.Versions, Problems: s.Health.Problems,
		})
	}

	return res, nil
}

func (h *hubAdminAPI) ListPlaySessions(ctx context.Context, _ *pb.ListPlaySessionsRequest) (*pb.ListPlaySessionsResponse, error) {
	res := &pb.ListPlaySessionsResponse{}
	for _, s := range h.play.AdminPlaySessions(ctx) {
		res.Sessions = append(res.Sessions, &pb.PlaySession{
			Id: s.ID, PlayerId: s.PlayerID, GameId: s.GameID, GameName: s.GameName, Station: s.Station,
			PlayerConnected: s.PlayerConnected, Started: s.Started.Unix(),
		})
	}

	return res, nil
}

func (h *hubAdminAPI) StopPlaySession(ctx context.Context, req *pb.StopPlaySessionRequest) (*pb.StopPlaySessionResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	err := h.play.AdminStopPlaySession(ctx, req.GetId())
	if errors.Is(err, play.ErrPlaySessionNotFound) {
		return nil, ErrPlaySessionNotFound
	}

	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.StopPlaySessionResponse{}, nil
}

// DeleteSaves removes the player's copy, as after their account is deleted. While the player's
// play session is open it is refused: the panel asks again once the hub has stopped the game.
func (h *hubAdminAPI) DeleteSaves(ctx context.Context, req *pb.DeleteSavesRequest) (*pb.DeleteSavesResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	if err := h.play.AdminForgetSaves(ctx, req.GetPlayerId()); errors.Is(err, play.ErrPlayerInSession) {
		return nil, ErrPlayerInSession
	} else if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	if err := h.saves.Delete(play.Player{UserID: req.GetPlayerId()}.DirectoryName()); err != nil { //coverage:ignore saves.Store.Delete ignores ErrNotExist and filepath.Glob swallows OS errors
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.DeleteSavesResponse{}, nil
}

// ListSaves lists the copies of the player's data the hub keeps, the newest first.
func (h *hubAdminAPI) ListSaves(_ context.Context, req *pb.ListSavesRequest) (*pb.ListSavesResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	versions, err := h.saves.Versions(play.Player{UserID: req.GetPlayerId()}.DirectoryName())
	if err != nil { //coverage:ignore saves.Store.Versions uses filepath.Glob which swallows OS errors
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	res := &pb.ListSavesResponse{}
	for _, v := range versions {
		res.Versions = append(res.Versions, &pb.SavesVersion{Version: v.Version, Size: v.Size})
	}

	return res, nil
}

// RestoreSaves makes an older copy of the player's data the newest again, while the player
// plays nowhere.
func (h *hubAdminAPI) RestoreSaves(ctx context.Context, req *pb.RestoreSavesRequest) (*pb.RestoreSavesResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	user := play.Player{UserID: req.GetPlayerId()}.DirectoryName()

	var version int64

	err := h.play.AdminRestoreSaves(ctx, req.GetPlayerId(), func() error {
		var err error

		version, err = h.saves.Restore(user, req.GetVersion())

		return err
	})
	switch {
	case err == nil:
		return &pb.RestoreSavesResponse{Version: version}, nil
	case errors.Is(err, play.ErrPlayerInSession):
		return nil, ErrPlayerInSession
	case errors.Is(err, play.ErrPlayerForgotten):
		return nil, ErrPlayerForgotten
	case errors.Is(err, saves.ErrNoSaves):
		return nil, ErrNoSavesCopy
	default:
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}
}

// ListEnrolled is the stations that came from the account pages.
func (h *hubAdminAPI) ListEnrolled(ctx context.Context, _ *pb.ListEnrolledRequest) (*pb.ListEnrolledResponse, error) {
	stations, err := h.enroll.List(ctx)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	res := &pb.ListEnrolledResponse{}

	for i := range stations {
		s := &stations[i]
		e := &pb.Enrolled{
			Id: s.ID, Name: s.Name, UserId: s.UserID, Username: s.Username, WireguardKey: s.WireGuardKey,
			Ip: s.IP, EnrolledAt: s.EnrolledAt.Unix(), State: s.State,
			IdentityKey: s.IdentityKey, DtlsFingerprint: s.DTLSFingerprint, StationCert: s.StationCert,
		}

		if s.Tunnel != nil {
			e.Address = s.Tunnel.Address
		}

		res.Stations = append(res.Stations, e)
	}

	return res, nil
}

// AcceptStation lets a waiting station in: the owner has added its peer on the VPS.
func (h *hubAdminAPI) AcceptStation(ctx context.Context, req *pb.AcceptStationRequest) (*pb.AcceptStationResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	err := h.enroll.Accept(ctx, req.GetId(), enroll.Tunnel{
		Address: req.GetAddress(), Endpoint: req.GetEndpoint(), ServerKey: req.GetServerKey(),
		HubTarget: req.GetHubTarget(), HubCA: req.GetHubCa(), Image: req.GetImage(),
	}, req.GetStationCert())
	if err != nil {
		return nil, enrollGRPCError(err)
	}

	return &pb.AcceptStationResponse{}, nil
}

// CertifyStation replaces the owner's certificate of an accepted station.
func (h *hubAdminAPI) CertifyStation(ctx context.Context, req *pb.CertifyStationRequest) (*pb.CertifyStationResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	if err := h.enroll.Certify(ctx, req.GetId(), req.GetStationCert()); err != nil {
		return nil, enrollGRPCError(err)
	}

	return &pb.CertifyStationResponse{}, nil
}

// BanStation bans the station and takes it, and its games, off the hub at once; the owner
// removes its peer from the VPS, which ends its streams.
func (h *hubAdminAPI) BanStation(ctx context.Context, req *pb.BanStationRequest) (*pb.BanStationResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	st, err := h.enroll.Ban(ctx, req.GetId())
	if err != nil {
		return nil, enrollGRPCError(err)
	}

	if st.Tunnel == nil {
		return &pb.BanStationResponse{}, nil
	}

	live, err := h.play.AdminStations(ctx)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	for i := range live {
		if live[i].Address == st.Tunnel.Address {
			if err := h.stations.DisconnectStation(ctx, live[i].Name); err != nil {
				return nil, ErrInternal.WithGRPCCode(codes.Internal)
			}
		}
	}

	return &pb.BanStationResponse{}, nil
}

// ForgetStation removes a banned station's record, for the owner who removes it from the
// register.
func (h *hubAdminAPI) ForgetStation(ctx context.Context, req *pb.ForgetStationRequest) (*pb.ForgetStationResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	if err := h.enroll.Forget(ctx, req.GetId()); err != nil {
		return nil, enrollGRPCError(err)
	}

	return &pb.ForgetStationResponse{}, nil
}
