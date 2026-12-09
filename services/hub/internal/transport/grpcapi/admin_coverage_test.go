package grpcapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	pbadmin "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/enroll"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type errAdminPolicy struct {
	fakeAdminPolicy
	listErr       error
	stopErr       error
	forgetErr     error
	restoreErr    error
	disconnectErr error
}

func (e *errAdminPolicy) AdminStations(ctx context.Context) ([]play.AdminStationDTO, error) {
	if e.listErr != nil {
		return nil, e.listErr
	}

	return e.fakeAdminPolicy.AdminStations(ctx)
}

func (e *errAdminPolicy) AdminStopPlaySession(ctx context.Context, id string) error {
	if e.stopErr != nil {
		return e.stopErr
	}

	return e.fakeAdminPolicy.AdminStopPlaySession(ctx, id)
}

func (e *errAdminPolicy) AdminForgetSaves(ctx context.Context, userID int64) error {
	if e.forgetErr != nil {
		return e.forgetErr
	}

	return e.fakeAdminPolicy.AdminForgetSaves(ctx, userID)
}

func (e *errAdminPolicy) AdminRestoreSaves(ctx context.Context, userID int64, restore func() error) error {
	if e.restoreErr != nil {
		return e.restoreErr
	}

	return e.fakeAdminPolicy.AdminRestoreSaves(ctx, userID, restore)
}

func (e *errAdminPolicy) DisconnectStation(ctx context.Context, id string) error {
	if e.disconnectErr != nil {
		return e.disconnectErr
	}

	return e.fakeAdminPolicy.DisconnectStation(ctx, id)
}

//nolint:paralleltest // shares test Redis DB
func TestAdminAPI_ErrorsAndEnrollmentLifecycle(t *testing.T) {
	ctx := context.Background()
	rc := openTestRedis(t, 12)
	en := enroll.New(rc)

	store, err := saves.NewStore(t.TempDir(), 3)
	require.NoError(t, err)

	policy := &errAdminPolicy{
		fakeAdminPolicy: fakeAdminPolicy{
			stations: []play.AdminStationDTO{{Name: "st-live", Address: "10.0.0.2"}},
		},
	}
	api := NewHubAdminAPI(policy, policy, store, en, nil).(*hubAdminAPI)
	api.Register(grpc.NewServer())

	// ListStations, StopPlaySession, DeleteSaves, ListSaves, RestoreSaves error paths.
	policy.listErr = errors.New("list fail")
	_, err = api.ListStations(ctx, &pbadmin.ListStationsRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	policy.listErr = nil

	policy.stopErr = errors.New("stop fail")
	_, err = api.StopPlaySession(ctx, &pbadmin.StopPlaySessionRequest{Id: "00000000-0000-0000-0000-000000000001"})
	assert.Equal(t, codes.Internal, status.Code(err))

	policy.stopErr = nil

	_, err = api.DeleteSaves(ctx, &pbadmin.DeleteSavesRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	policy.forgetErr = errors.New("forget fail")
	_, err = api.DeleteSaves(ctx, &pbadmin.DeleteSavesRequest{PlayerId: 1})
	assert.Equal(t, codes.Internal, status.Code(err))

	policy.forgetErr = nil

	_, err = api.ListSaves(ctx, &pbadmin.ListSavesRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = api.RestoreSaves(ctx, &pbadmin.RestoreSavesRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	policy.restoreErr = play.ErrPlayerForgotten
	_, err = api.RestoreSaves(ctx, &pbadmin.RestoreSavesRequest{PlayerId: 1, Version: 1})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	policy.restoreErr = errors.New("restore fail")
	_, err = api.RestoreSaves(ctx, &pbadmin.RestoreSavesRequest{PlayerId: 1, Version: 1})
	assert.Equal(t, codes.Internal, status.Code(err))

	policy.restoreErr = nil

	// Enroll a station, list it, accept it, certify it, ban it, forget it.
	code, _, err := en.CreateCode(ctx, 1, "alice")
	require.NoError(t, err)
	require.NoError(t, en.Enroll(ctx, code, "st-en", enroll.Keys{WireGuard: "wg", Identity: "id"}, "tok-1", "198.51.100.4"))

	// Pending station banned before accept (no tunnel) + forget.
	codeNoTun, _, err := en.CreateCode(ctx, 2, "bob")
	require.NoError(t, err)
	require.NoError(t, en.Enroll(ctx, codeNoTun, "st-notun", enroll.Keys{WireGuard: "wg2", Identity: "id2"}, "tok-2", "198.51.100.5"))

	listed, err := api.ListEnrolled(ctx, &pbadmin.ListEnrolledRequest{})
	require.NoError(t, err)
	require.Len(t, listed.GetStations(), 2)

	var stEnID, stNoTunID string

	for _, s := range listed.GetStations() {
		if s.GetName() == "st-en" {
			stEnID = s.GetId()
		} else {
			stNoTunID = s.GetId()
		}
	}

	missingID := "00000000-0000-0000-0000-000000000099"
	validKey44 := strings.Repeat("K", 43) + "="
	// AcceptStation validation, unknown, success, already accepted (ErrNotPending).
	_, err = api.AcceptStation(ctx, &pbadmin.AcceptStationRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.AcceptStation(ctx, &pbadmin.AcceptStationRequest{
		Id: missingID, Address: "10.0.0.2", Endpoint: "198.51.100.4:51820", ServerKey: validKey44, HubTarget: "hub:443", Image: "st:1", StationCert: []byte("c"),
	})
	assert.Equal(t, codes.NotFound, status.Code(err))

	// CertifyStation before accept -> FailedPrecondition.
	_, err = api.CertifyStation(ctx, &pbadmin.CertifyStationRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.CertifyStation(ctx, &pbadmin.CertifyStationRequest{Id: missingID, StationCert: []byte("c")})
	assert.Equal(t, codes.NotFound, status.Code(err))
	_, err = api.CertifyStation(ctx, &pbadmin.CertifyStationRequest{Id: stEnID, StationCert: []byte("c")})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	_, err = api.AcceptStation(ctx, &pbadmin.AcceptStationRequest{
		Id: stEnID, Address: "10.0.0.2", Endpoint: "198.51.100.4:51820", ServerKey: validKey44, HubTarget: "hub:443", Image: "st:1", StationCert: []byte("c1"),
	})
	require.NoError(t, err)
	_, err = api.AcceptStation(ctx, &pbadmin.AcceptStationRequest{
		Id: stEnID, Address: "10.0.0.2", Endpoint: "198.51.100.4:51820", ServerKey: validKey44, HubTarget: "hub:443", Image: "st:1", StationCert: []byte("c1"),
	})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	_, err = api.CertifyStation(ctx, &pbadmin.CertifyStationRequest{Id: stEnID, StationCert: []byte("c2")})
	require.NoError(t, err)

	listed, err = api.ListEnrolled(ctx, &pbadmin.ListEnrolledRequest{})
	require.NoError(t, err)
	assert.NotEmpty(t, listed.GetStations()[0].GetAddress()+listed.GetStations()[1].GetAddress())

	// ForgetStation before ban -> FailedPrecondition.
	_, err = api.ForgetStation(ctx, &pbadmin.ForgetStationRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.ForgetStation(ctx, &pbadmin.ForgetStationRequest{Id: missingID})
	assert.Equal(t, codes.NotFound, status.Code(err))
	_, err = api.ForgetStation(ctx, &pbadmin.ForgetStationRequest{Id: stEnID})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	// BanStation: validation, unknown, no-tunnel, with-tunnel disconnect error & success.
	_, err = api.BanStation(ctx, &pbadmin.BanStationRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.BanStation(ctx, &pbadmin.BanStationRequest{Id: missingID})
	assert.Equal(t, codes.NotFound, status.Code(err))

	_, err = api.BanStation(ctx, &pbadmin.BanStationRequest{Id: stNoTunID})
	require.NoError(t, err)

	policy.listErr = errors.New("admin stations fail")
	_, err = api.BanStation(ctx, &pbadmin.BanStationRequest{Id: stEnID})
	assert.Equal(t, codes.Internal, status.Code(err))

	policy.listErr = nil

	// Re-enroll or use another accepted station to test DisconnectStation error & success on BanStation.
	code3, _, err := en.CreateCode(ctx, 3, "carol")
	require.NoError(t, err)
	require.NoError(t, en.Enroll(ctx, code3, "st-en3", enroll.Keys{WireGuard: "wg3", Identity: "id3"}, "tok-3", "198.51.100.6"))
	listed, err = api.ListEnrolled(ctx, &pbadmin.ListEnrolledRequest{})
	require.NoError(t, err)

	var st3ID string

	for _, s := range listed.GetStations() {
		if s.GetName() == "st-en3" {
			st3ID = s.GetId()
		}
	}

	_, err = api.AcceptStation(ctx, &pbadmin.AcceptStationRequest{
		Id: st3ID, Address: "10.0.0.2", Endpoint: "198.51.100.4:51820", ServerKey: validKey44, HubTarget: "hub:443", Image: "st:1", StationCert: []byte("c3"),
	})
	require.NoError(t, err)

	policy.disconnectErr = errors.New("disc fail")
	_, err = api.BanStation(ctx, &pbadmin.BanStationRequest{Id: st3ID})
	assert.Equal(t, codes.Internal, status.Code(err))

	policy.disconnectErr = nil

	// st3 is already banned in Redis, so ban st4 to test happy-path disconnect.
	code4, _, err := en.CreateCode(ctx, 4, "dave")
	require.NoError(t, err)
	require.NoError(t, en.Enroll(ctx, code4, "st-en4", enroll.Keys{WireGuard: "wg4", Identity: "id4"}, "tok-4", "198.51.100.7"))
	listed, err = api.ListEnrolled(ctx, &pbadmin.ListEnrolledRequest{})
	require.NoError(t, err)

	var st4ID string

	for _, s := range listed.GetStations() {
		if s.GetName() == "st-en4" {
			st4ID = s.GetId()
		}
	}

	_, err = api.AcceptStation(ctx, &pbadmin.AcceptStationRequest{
		Id: st4ID, Address: "10.0.0.2", Endpoint: "198.51.100.4:51820", ServerKey: validKey44, HubTarget: "hub:443", Image: "st:1", StationCert: []byte("c4"),
	})
	require.NoError(t, err)
	_, err = api.BanStation(ctx, &pbadmin.BanStationRequest{Id: st4ID})
	require.NoError(t, err)
	assert.Contains(t, policy.disconnected, "st-live")

	_, err = api.ForgetStation(ctx, &pbadmin.ForgetStationRequest{Id: st4ID})
	require.NoError(t, err)

	// Closed Redis exercises internal error paths for enrollment admin methods.
	_ = rc.Close()
	_, err = api.ListEnrolled(ctx, &pbadmin.ListEnrolledRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.AcceptStation(ctx, &pbadmin.AcceptStationRequest{
		Id: missingID, Address: "10.0.0.2", Endpoint: "198.51.100.4:51820", ServerKey: validKey44, HubTarget: "hub:443", Image: "st:1", StationCert: []byte("cx"),
	})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.CertifyStation(ctx, &pbadmin.CertifyStationRequest{Id: missingID, StationCert: []byte("c")})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.BanStation(ctx, &pbadmin.BanStationRequest{Id: missingID})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.ForgetStation(ctx, &pbadmin.ForgetStationRequest{Id: missingID})
	assert.Equal(t, codes.Internal, status.Code(err))
}
