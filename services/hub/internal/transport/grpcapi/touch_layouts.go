package grpcapi

import (
	"context"
	"errors"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/touchlayouts"
	"google.golang.org/grpc/codes"
)

// WithTouchLayouts makes the api keep the players' touch gamepad layouts.
func (h *hubSignalingAPI) WithTouchLayouts(store *touchlayouts.Store) *hubSignalingAPI {
	h.touch = store
	return h
}

// touchPlayer is the logged-in player whose layouts a request is about.
func (h *hubSignalingAPI) touchPlayer(ctx context.Context) (string, error) {
	if h.touch == nil {
		return "", ErrInternal.WithGRPCCode(codes.Unimplemented)
	}

	player, err := h.play.VerifyPlayer(ctx, playerCredentials(ctx))
	if err != nil {
		if refused := authError(err); refused != nil {
			return "", refused
		}

		return "", ErrInternal.WithGRPCCode(codes.Internal)
	}

	return player.DirectoryName(), nil
}

// TouchLayouts gives the logged-in player's touch gamepad layouts; empty when they kept none.
func (h *hubSignalingAPI) TouchLayouts(ctx context.Context, _ *pb.TouchLayoutsRequest) (*pb.TouchLayoutsResponse, error) {
	user, err := h.touchPlayer(ctx)
	if err != nil {
		return nil, err
	}

	data, err := h.touch.Get(user)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.TouchLayoutsResponse{Layouts: string(data)}, nil
}

// SetTouchLayouts keeps the logged-in player's touch gamepad layouts.
func (h *hubSignalingAPI) SetTouchLayouts(ctx context.Context, req *pb.SetTouchLayoutsRequest) (*pb.SetTouchLayoutsResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	}

	user, err := h.touchPlayer(ctx)
	if err != nil {
		return nil, err
	}

	switch err := h.touch.Put(user, []byte(req.GetLayouts())); {
	case errors.Is(err, touchlayouts.ErrBadLayouts):
		return nil, ErrInvalidRequest.WithGRPCCode(codes.InvalidArgument)
	case errors.Is(err, touchlayouts.ErrDeleted):
		// The account is deleted: its data is not kept again.
		return nil, ErrNotAllowed.WithGRPCCode(codes.PermissionDenied)
	case err != nil:
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.SetTouchLayoutsResponse{}, nil
}
