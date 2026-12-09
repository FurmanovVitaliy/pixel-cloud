package authadmin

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

type fakeAuthAdmin struct {
	pb.UnimplementedAuthAdminServer
	blocked map[int64]bool
	deleted []int64
	err     error
}

// ListUsers answers in two pages: bob, then carol.
func (f *fakeAuthAdmin) ListUsers(_ context.Context, req *pb.ListUsersRequest) (*pb.ListUsersResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	if req.GetAfterId() == 0 {
		return &pb.ListUsersResponse{Users: []*pb.User{{Id: 2, Email: "bob@example.com", Username: "bob", Provider: "local"}}, NextAfterId: 2}, nil
	}

	return &pb.ListUsersResponse{Users: []*pb.User{{Id: 3, Email: "carol@example.com", Username: "carol", Provider: "local"}}}, nil
}

func (f *fakeAuthAdmin) ListLoginSessions(_ context.Context, req *pb.ListLoginSessionsRequest) (*pb.ListLoginSessionsResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	if req.GetAfterUserId() == 0 {
		return &pb.ListLoginSessionsResponse{
			Sessions:        []*pb.LoginSession{{Id: "s-1", UserId: 2, Device: "Firefox", Country: "DE", Created: 1_700_000_000, LastActive: 1_700_000_600}},
			NextAfterUserId: 2,
		}, nil
	}

	return &pb.ListLoginSessionsResponse{}, nil
}

func (f *fakeAuthAdmin) RevokeLoginSession(context.Context, *pb.RevokeLoginSessionRequest) (*pb.RevokeLoginSessionResponse, error) {
	return &pb.RevokeLoginSessionResponse{}, f.err
}

func (f *fakeAuthAdmin) SetBlocked(_ context.Context, req *pb.SetBlockedRequest) (*pb.SetBlockedResponse, error) {
	f.blocked[req.GetUserId()] = req.GetBlocked()
	return &pb.SetBlockedResponse{}, f.err
}

func (f *fakeAuthAdmin) CreateInvite(context.Context, *pb.CreateInviteRequest) (*pb.CreateInviteResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.CreateInviteResponse{Id: 9, Code: "CODE", Expires: 1_700_600_000}, nil
}

func (f *fakeAuthAdmin) ListInvites(context.Context, *pb.ListInvitesRequest) (*pb.ListInvitesResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	return &pb.ListInvitesResponse{Invites: []*pb.Invite{{Id: 9, Role: 1, Created: 1_700_000_000, Expires: 1_700_600_000}}}, nil
}

func (f *fakeAuthAdmin) RevokeInvite(context.Context, *pb.RevokeInviteRequest) (*pb.RevokeInviteResponse, error) {
	return &pb.RevokeInviteResponse{}, f.err
}

func (f *fakeAuthAdmin) DeleteUser(_ context.Context, req *pb.DeleteUserRequest) (*pb.DeleteUserResponse, error) {
	f.deleted = append(f.deleted, req.GetUserId())
	return &pb.DeleteUserResponse{}, f.err
}

func serveAuthAdmin(t *testing.T, d *ownerdir.Dir) (string, *fakeAuthAdmin) {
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
	fake := &fakeAuthAdmin{blocked: map[int64]bool{}}
	pb.RegisterAuthAdminServer(server, fake)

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

func TestAuthAdmin_ReachesAuthWithThePanelCert(t *testing.T) {
	t.Parallel()
	d := newDir(t)
	addr, fake := serveAuthAdmin(t, d)
	require.NoError(t, d.SaveSettings(registry.Settings{AuthAdmin: addr, KeepDaily: 1}))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	a, err := Dial(ctx, d)
	require.NoError(t, err)

	defer a.Close()

	users, err := a.Users(ctx)
	require.NoError(t, err)
	assert.Equal(t, []User{
		{ID: 2, Email: "bob@example.com", Username: "bob", Provider: "local"},
		{ID: 3, Email: "carol@example.com", Username: "carol", Provider: "local"},
	}, users, "every page is read")

	logins, err := a.LoginSessions(ctx)
	require.NoError(t, err)
	assert.Equal(t, []LoginSession{{ID: "s-1", UserID: 2, Device: "Firefox", Country: "DE", Created: time.Unix(1_700_000_000, 0), LastActive: time.Unix(1_700_000_600, 0)}}, logins)
	require.NoError(t, a.SetBlocked(ctx, 2, true))
	assert.True(t, fake.blocked[2])

	inv, err := a.CreateInvite(ctx, 0)
	require.NoError(t, err)
	assert.Equal(t, CreatedInvite{ID: 9, Code: "CODE", Expires: time.Unix(1_700_600_000, 0)}, inv)

	invites, err := a.Invites(ctx)
	require.NoError(t, err)
	require.Len(t, invites, 1)
	require.NoError(t, a.RevokeInvite(ctx, 9))
	require.NoError(t, a.RevokeLoginSession(ctx, "s-1"))

	require.NoError(t, a.DeleteUser(ctx, 2))
	assert.Equal(t, []int64{2}, fake.deleted)

	fake.err = status.Error(codes.Internal, "boom")
	_, err = a.Users(ctx)
	require.Error(t, err)
	_, err = a.LoginSessions(ctx)
	require.Error(t, err)
	_, err = a.CreateInvite(ctx, 0)
	require.Error(t, err)
	_, err = a.Invites(ctx)
	require.Error(t, err)

	// Dial errors: no VPS, damaged settings.json
	_, err = Dial(ctx, ownerdir.Open(t.TempDir()))
	require.Error(t, err)

	badDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(badDir, "settings.json"), []byte("{"), 0o600))
	_, err = Dial(ctx, ownerdir.Open(badDir))
	require.Error(t, err)
}

func TestSettings_AuthAdminOnlyLoopback(t *testing.T) {
	t.Parallel()
	require.NoError(t, registry.Settings{AuthAdmin: "127.0.0.1:44049", KeepDaily: 1}.Check())
	assert.Error(t, registry.Settings{AuthAdmin: "10.0.0.1:44049", KeepDaily: 1}.Check())
}
