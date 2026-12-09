package grpcapi

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// players knows one player by the access token "good".
type players struct {
	// alive, when set, is the only sessions that still hold. Nil means every session does,
	// which the tests that do not care about a particular login rely on.
	alive map[string]bool
}

func (p players) LoginAlive(_ context.Context, _ int64, session string) (bool, error) {
	if p.alive == nil {
		return true, nil
	}

	return p.alive[session], nil
}

func (players) VerifyPlayer(_ context.Context, creds play.Credentials) (play.Player, error) {
	switch creds.AccessToken {
	case "good":
		return play.Player{UserID: 1}, nil
	case "good3":
		return play.Player{UserID: 3}, nil
	}

	return play.Player{}, play.ErrUnauthenticated
}

func withCookies(cookie string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs("grpcgateway-cookie", cookie))
}

// The library is for logged-in players unless it is public.
func TestLibraryViewer(t *testing.T) {
	t.Parallel()

	p := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)

	closed := &hubGameAPI{play: p}
	_, err := closed.viewer(context.Background())
	assert.Equal(t, codes.Unauthenticated, status.Code(err), "%v", err)
	player, err := closed.viewer(withCookies("access_token=good; session_id=s"))
	require.NoError(t, err)
	assert.Equal(t, int64(1), player.UserID)

	open := &hubGameAPI{play: p, public: true}
	player, err = open.viewer(context.Background())
	require.NoError(t, err)
	assert.Nil(t, player, "nobody is logged in")
}

// The player's address is the first one the gateway forwarded.
func TestPlayerIP(t *testing.T) {
	t.Parallel()

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-forwarded-for", "203.0.113.5, 10.0.0.1"))
	assert.Equal(t, "203.0.113.5", playerIP(ctx))
	assert.Empty(t, playerIP(context.Background()))
}

func TestIceServers_OnlyForALoggedInPlayer(t *testing.T) {
	t.Parallel()

	api := &hubSignalingAPI{
		play: play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil),
		ice: ice.Config{
			StunURLs:   []string{"stun:stun.example:3478"},
			TurnURLs:   []string{"turn:vps.example:3478"},
			TurnSecret: "secret",
			TurnTTL:    time.Hour,
		},
	}
	as := func(token string) context.Context { return withCookies("access_token=" + token + "; session_id=s") }

	_, err := api.IceServers(as("bad"), &pb.IceServersRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	res, err := api.IceServers(as("good"), &pb.IceServersRequest{})
	require.NoError(t, err)
	require.Len(t, res.IceServers, 2)
	assert.Empty(t, res.IceServers[0].Username)
	assert.True(t, strings.HasSuffix(res.IceServers[1].Username, ":user_1"), "the password is the player's own")
	assert.NotEmpty(t, res.IceServers[1].Credential)
}
