package grpcapi

import (
	"context"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"google.golang.org/grpc/codes"
)

// MyStats returns the logged-in player's own stats.
func (h *hubSignalingAPI) MyStats(ctx context.Context, _ *pb.MyStatsRequest) (*pb.MyStatsResponse, error) {
	sum, err := h.play.MyStats(ctx, playerCredentials(ctx))
	if err != nil {
		if refused := authError(err); refused != nil {
			return nil, refused
		}

		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	resp := &pb.MyStatsResponse{
		PlayedMs: sum.Played.Milliseconds(), HostedMs: sum.Hosted.Milliseconds(), Sessions: sum.Sessions,
		FavoriteGameId: sum.FavoriteGame, Guests: sum.Guests, Points: sum.Points,
	}

	if sum.Last != nil {
		resp.Last = &pb.LastSession{GameId: sum.Last.GameID, PlayedMs: sum.Last.Played, EndedAtMs: sum.Last.EndedAt.UnixMilli()}
	}

	for _, b := range sum.Badges {
		resp.Badges = append(resp.Badges, &pb.Badge{Id: b.ID, Progress: b.Progress, Goal: b.Goal, Earned: b.Earned, Reward: b.Reward})
	}

	if len(sum.GamePlayed) > 0 {
		resp.GamePlayedMs = make(map[string]int64, len(sum.GamePlayed))
		for id, d := range sum.GamePlayed {
			resp.GamePlayedMs[id] = d.Milliseconds()
		}
	}

	return resp, nil
}
