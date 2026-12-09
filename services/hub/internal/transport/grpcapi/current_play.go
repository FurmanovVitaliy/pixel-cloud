package grpcapi

import (
	"context"
	"errors"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"google.golang.org/grpc/codes"
)

// CurrentPlay tells the player whether they have a play session, so the site can show it on
// the game's tile and page and offer the way back to it from any device.
func (h *hubSignalingAPI) CurrentPlay(ctx context.Context, _ *pb.CurrentPlayRequest) (*pb.CurrentPlayResponse, error) {
	current, ok, err := h.play.CurrentPlay(ctx, playerCredentials(ctx))
	if err != nil {
		if refused := authError(err); refused != nil {
			return nil, refused
		}

		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	if !ok {
		return &pb.CurrentPlayResponse{}, nil
	}

	return &pb.CurrentPlayResponse{
		Active:         true,
		GameId:         current.GameID,
		Connected:      current.Connected,
		LoginSessionId: current.LoginSession,
	}, nil
}

// EndPlay ends the player's own session, so they can start another game at once.
func (h *hubSignalingAPI) EndPlay(ctx context.Context, req *pb.EndPlayRequest) (*pb.EndPlayResponse, error) {
	err := h.play.EndPlay(ctx, playerCredentials(ctx), req.GetGameId())
	if err != nil {
		if refused := authError(err); refused != nil {
			return nil, refused
		}

		if errors.Is(err, play.ErrPlaySessionNotFound) {
			return nil, ErrSessionNotFound.WithGRPCCode(codes.NotFound)
		}

		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.EndPlayResponse{}, nil
}
