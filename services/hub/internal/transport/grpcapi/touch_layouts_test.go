package grpcapi

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/touchlayouts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTouchLayouts_KeepsEachPlayersOwn(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dir := t.TempDir()
	store, err := touchlayouts.NewStore(dir)
	require.NoError(t, err)

	p := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)
	api := NewHubSignalingAPI(p, nil, ice.Config{}).WithTouchLayouts(store)
	authCtx := withCookies("access_token=good; session_id=s1")

	// Without a login, nothing.
	_, err = api.TouchLayouts(ctx, &pb.TouchLayoutsRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = api.SetTouchLayouts(ctx, &pb.SetTouchLayoutsRequest{Layouts: `{}`})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	// None kept yet: empty.
	got, err := api.TouchLayouts(authCtx, &pb.TouchLayoutsRequest{})
	require.NoError(t, err)
	assert.Empty(t, got.GetLayouts())

	_, err = api.SetTouchLayouts(authCtx, &pb.SetTouchLayoutsRequest{Layouts: `{"v":1,"active":1}`})
	require.NoError(t, err)
	got, err = api.TouchLayouts(authCtx, &pb.TouchLayoutsRequest{})
	require.NoError(t, err)
	assert.JSONEq(t, `{"v":1,"active":1}`, got.GetLayouts())

	// Not a JSON object, or too large: refused, the kept ones stay.
	for _, bad := range []string{`[1]`, `{"v":`, `{"a":"` + strings.Repeat("x", touchlayouts.MaxBytes) + `"}`} {
		_, err = api.SetTouchLayouts(authCtx, &pb.SetTouchLayoutsRequest{Layouts: bad})
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	}

	got, err = api.TouchLayouts(authCtx, &pb.TouchLayoutsRequest{})
	require.NoError(t, err)
	assert.JSONEq(t, `{"v":1,"active":1}`, got.GetLayouts())

	// A deleted account keeps nothing again.
	user := play.Player{UserID: 1}.DirectoryName()
	require.NoError(t, os.WriteFile(filepath.Join(dir, saves.DeletedMark(user)), nil, 0o600))

	_, err = api.SetTouchLayouts(authCtx, &pb.SetTouchLayoutsRequest{Layouts: `{}`})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestTouchLayouts_AnswersUnimplementedWithoutAStoreAndInternalOnAFailedLogin(t *testing.T) {
	t.Parallel()

	authCtx := withCookies("access_token=good; session_id=s1")

	p := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)
	_, err := NewHubSignalingAPI(p, nil, ice.Config{}).TouchLayouts(authCtx, &pb.TouchLayoutsRequest{})
	assert.Equal(t, codes.Unimplemented, status.Code(err))

	store, err := touchlayouts.NewStore(t.TempDir())
	require.NoError(t, err)
	pFail := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, failingPlayers{err: errors.New("boom")}, nil)
	_, err = NewHubSignalingAPI(pFail, nil, ice.Config{}).WithTouchLayouts(store).TouchLayouts(authCtx, &pb.TouchLayoutsRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
}

func TestTouchLayouts_AnswersInternalWhenTheDiskFails(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store, err := touchlayouts.NewStore(dir)
	require.NoError(t, err)

	// A directory where the player's file goes: it can be neither read nor replaced.
	require.NoError(t, os.Mkdir(filepath.Join(dir, touchlayouts.Dir, play.Player{UserID: 1}.DirectoryName()+".json"), 0o700))

	p := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)
	api := NewHubSignalingAPI(p, nil, ice.Config{}).WithTouchLayouts(store)
	authCtx := withCookies("access_token=good; session_id=s1")

	_, err = api.TouchLayouts(authCtx, &pb.TouchLayoutsRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	_, err = api.SetTouchLayouts(authCtx, &pb.SetTouchLayoutsRequest{Layouts: `{}`})
	assert.Equal(t, codes.Internal, status.Code(err))
}
