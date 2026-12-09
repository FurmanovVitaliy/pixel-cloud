package hubadmin

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type fakeHubAdmin struct {
	pb.UnimplementedHubAdminServer
	stopped      []string
	deletedSaves []int64
	err          error
}

func (f *fakeHubAdmin) ListStations(context.Context, *pb.ListStationsRequest) (*pb.ListStationsResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.ListStationsResponse{Stations: []*pb.Station{{Name: "station-1", Address: "10.0.0.2", ConnectedSince: 1_700_000_000, Cpu: 12, PlayerSlots: 2, Games: 4, Available: true, Connected: true}}}, nil
}

func (f *fakeHubAdmin) ListPlaySessions(context.Context, *pb.ListPlaySessionsRequest) (*pb.ListPlaySessionsResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.ListPlaySessionsResponse{Sessions: []*pb.PlaySession{{Id: "s-1", PlayerId: 7, GameName: "Elden Ring", Station: "station-1", Started: 1_700_000_000}}}, nil
}

func (f *fakeHubAdmin) DeleteSaves(_ context.Context, req *pb.DeleteSavesRequest) (*pb.DeleteSavesResponse, error) {
	f.deletedSaves = append(f.deletedSaves, req.GetPlayerId())
	return &pb.DeleteSavesResponse{}, f.err
}

func (f *fakeHubAdmin) StopPlaySession(_ context.Context, req *pb.StopPlaySessionRequest) (*pb.StopPlaySessionResponse, error) {
	f.stopped = append(f.stopped, req.GetId())
	return &pb.StopPlaySessionResponse{}, f.err
}

func (f *fakeHubAdmin) ListEnrolled(context.Context, *pb.ListEnrolledRequest) (*pb.ListEnrolledResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.ListEnrolledResponse{Stations: []*pb.Enrolled{{Id: "e-1", Name: "alice-pc", State: EnrollPending}}}, nil
}

func (f *fakeHubAdmin) AcceptStation(context.Context, *pb.AcceptStationRequest) (*pb.AcceptStationResponse, error) {
	return &pb.AcceptStationResponse{}, f.err
}

func (f *fakeHubAdmin) CertifyStation(context.Context, *pb.CertifyStationRequest) (*pb.CertifyStationResponse, error) {
	return &pb.CertifyStationResponse{}, f.err
}

func (f *fakeHubAdmin) BanStation(context.Context, *pb.BanStationRequest) (*pb.BanStationResponse, error) {
	return &pb.BanStationResponse{}, f.err
}

func (f *fakeHubAdmin) ForgetStation(context.Context, *pb.ForgetStationRequest) (*pb.ForgetStationResponse, error) {
	return &pb.ForgetStationResponse{}, f.err
}

func (f *fakeHubAdmin) ListSaves(context.Context, *pb.ListSavesRequest) (*pb.ListSavesResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.ListSavesResponse{Versions: []*pb.SavesVersion{{Version: 123, Size: 456}}}, nil
}

func (f *fakeHubAdmin) RestoreSaves(context.Context, *pb.RestoreSavesRequest) (*pb.RestoreSavesResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.RestoreSavesResponse{Version: 789}, nil
}

func (f *fakeHubAdmin) ListSessionReports(context.Context, *pb.ListSessionReportsRequest) (*pb.ListSessionReportsResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.ListSessionReportsResponse{Reports: []*pb.SessionReportEntry{{Id: "r-1", Station: "alice-pc"}}}, nil
}

func (f *fakeHubAdmin) GetSessionReport(context.Context, *pb.GetSessionReportRequest) (*pb.GetSessionReportResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.GetSessionReportResponse{
		Entry:    &pb.SessionReportEntry{Id: "r-1", Station: "alice-pc"},
		Detail:   "crashed",
		Versions: map[string]string{"os": "linux"},
		Files:    []*pb.SessionReportFile{{Name: "log.txt", Tail: []byte("tail")}},
	}, nil
}

// serveHubAdmin is the hub's admin listener of the directory's VPS: its certificate and the
// clients it takes are the directory's CA's.
func serveHubAdmin(t *testing.T, d *ownerdir.Dir) (string, *fakeHubAdmin) {
	t.Helper()

	cert, err := tls.LoadX509KeyPair(filepath.Join(d.Path(), "hub.pem"), filepath.Join(d.Path(), "hub.key"))
	require.NoError(t, err)
	caPEM, err := os.ReadFile(filepath.Join(d.Path(), "ca.pem"))
	require.NoError(t, err)

	clients := x509.NewCertPool()
	require.True(t, clients.AppendCertsFromPEM(caPEM))
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: clients, MinVersion: tls.VersionTLS13,
	})))
	fake := &fakeHubAdmin{}
	pb.RegisterHubAdminServer(server, fake)

	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go server.Serve(l)

	t.Cleanup(server.Stop)

	return l.Addr().String(), fake
}

func newDir(t *testing.T) *ownerdir.Dir {
	t.Helper()

	dir := t.TempDir()
	_, err := ownerdir.Init(dir, registry.InitParams{
		Endpoint:  "198.51.100.1:51820",
		ServerKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		Network:   "10.0.0.1/24",
		HubPort:   44046,
		Image:     "registry.local/pixel-cloud/session@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	})
	require.NoError(t, err)

	return ownerdir.Open(dir)
}

func TestHubAdmin_ReachesTheHubWithThePanelCert(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	addr, fake := serveHubAdmin(t, d)
	require.NoError(t, d.SaveSettings(registry.Settings{HubAdmin: addr, KeepDaily: 1}))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hub, err := Dial(ctx, d)
	require.NoError(t, err)

	defer hub.Close()

	stations, err := hub.Stations(ctx)
	require.NoError(t, err)
	assert.Equal(t, []LiveStation{{
		Name: "station-1", Address: "10.0.0.2", ConnectedSince: time.Unix(1_700_000_000, 0),
		CPU: 12, PlayerSlots: 2, Games: 4, Available: true, Connected: true,
	}}, stations)

	sessions, err := hub.PlaySessions(ctx)
	require.NoError(t, err)
	assert.Equal(t, []PlaySession{{ID: "s-1", PlayerID: 7, GameName: "Elden Ring", Station: "station-1", Started: time.Unix(1_700_000_000, 0)}}, sessions)
	require.NoError(t, hub.StopPlaySession(ctx, "s-1"))
	assert.Equal(t, []string{"s-1"}, fake.stopped)
	require.NoError(t, hub.DeleteSaves(ctx, 7))
	assert.Equal(t, []int64{7}, fake.deletedSaves)

	assert.Equal(t, "a 1 · b 2", LiveStation{Versions: map[string]string{"b": "2", "a": "1"}}.VersionsLine())

	enrolled, err := hub.Enrolled(ctx)
	require.NoError(t, err)
	require.Len(t, enrolled, 1)
	require.NoError(t, hub.AcceptStation(ctx, "e-1", ownerdir.Admission{Address: "10.0.0.2"}))
	require.NoError(t, hub.CertifyStation(ctx, "e-1", []byte("cert")))
	require.NoError(t, hub.BanStation(ctx, "e-1"))
	require.NoError(t, hub.ForgetStation(ctx, "e-1"))

	versions, err := hub.SavesVersions(ctx, 7)
	require.NoError(t, err)
	require.Len(t, versions, 1)

	restored, err := hub.RestoreSaves(ctx, 7, 123)
	require.NoError(t, err)
	assert.Equal(t, int64(789), restored)

	reports, err := hub.SessionReports(ctx)
	require.NoError(t, err)
	require.Len(t, reports, 1)

	report, err := hub.SessionReport(ctx, "r-1")
	require.NoError(t, err)
	assert.Equal(t, "crashed", report.Detail)

	fake.err = status.Error(codes.Internal, "boom")
	_, err = hub.Stations(ctx)
	require.Error(t, err)
	_, err = hub.PlaySessions(ctx)
	require.Error(t, err)
	_, err = hub.Enrolled(ctx)
	require.Error(t, err)
	_, err = hub.SavesVersions(ctx, 7)
	require.Error(t, err)
	_, err = hub.RestoreSaves(ctx, 7, 123)
	require.Error(t, err)
	_, err = hub.SessionReports(ctx)
	require.Error(t, err)
	_, err = hub.SessionReport(ctx, "r-1")
	require.Error(t, err)

	_, err = Dial(ctx, ownerdir.Open(t.TempDir()))
	require.Error(t, err)

	badDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(badDir, "settings.json"), []byte("{"), 0o600))
	_, err = Dial(ctx, ownerdir.Open(badDir))
	require.Error(t, err)
}

// Another owner's panel, with a certificate from another CA, does not get in.
func TestHubAdmin_AnotherCAIsRefused(t *testing.T) {
	t.Parallel()
	addr, _ := serveHubAdmin(t, newDir(t))
	other := newDir(t)
	require.NoError(t, other.SaveSettings(registry.Settings{HubAdmin: addr, KeepDaily: 1}))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hub, err := Dial(ctx, other)
	if err == nil {
		defer hub.Close()

		_, err = hub.Stations(ctx)
	}

	assert.Error(t, err)
}

func TestSettings_HubAdminOnlyLoopback(t *testing.T) {
	t.Parallel()

	for _, addr := range []string{"127.0.0.1:44048", "localhost:44048"} {
		require.NoError(t, registry.Settings{HubAdmin: addr, KeepDaily: 1}.Check(), addr)
	}

	for _, addr := range []string{"10.0.0.1:44048", "127.0.0.1", "-oX:1", filepath.Join("a", "b")} {
		assert.Error(t, registry.Settings{HubAdmin: addr, KeepDaily: 1}.Check(), addr)
	}
}
