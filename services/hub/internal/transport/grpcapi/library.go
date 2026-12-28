package grpcapi

import (
	"context"
	"errors"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
)

type hubGameAPI struct {
	pb.UnimplementedGameLibraryServer
	play    *play.Service
	library *library.Service
}

// NewHubAPI creates a hub game library API.
func NewHubAPI(playSvc *play.Service, lib *library.Service) ServerAPI {
	return &hubGameAPI{play: playSvc, library: lib}
}

// viewer checks that the caller may read the library, a logged-in player, and returns who they
// are. A visitor without a login is refused.
func (a *hubGameAPI) viewer(ctx context.Context) (*play.Player, error) {
	player, err := a.play.VerifyPlayer(ctx, playerCredentials(ctx))
	if err == nil {
		return &player, nil
	}

	if refused := authError(err); refused != nil {
		return nil, refused
	}

	return nil, ErrInternal.WithGRPCCode(codes.Internal)
}

// steamLibrary is the viewer's Steam games in the steam mode; nil otherwise.
func (a *hubGameAPI) steamLibrary(ctx context.Context, player *play.Player, refresh bool) (*pb.SteamLibrary, error) {
	if a.play.Mode() != play.ModeSteam || player == nil {
		return nil, nil
	}

	lib, err := a.play.PlayerSteamLibrary(ctx, *player, refresh)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	out := &pb.SteamLibrary{
		Linked:                lib.Linked,
		Visible:               lib.Visible,
		OwnedGameIds:          lib.OwnedGameIDs,
		Unavailable:           lib.Unavailable,
		AchievementsSupported: lib.AchievementsSupported,
	}

	if !lib.RefreshedAt.IsZero() {
		out.RefreshedAt = lib.RefreshedAt.Unix()
	}

	if len(lib.Playtime) > 0 {
		out.Playtime = make(map[string]*pb.SteamGamePlaytime, len(lib.Playtime))
		for id, entry := range lib.Playtime {
			item := &pb.SteamGamePlaytime{PlayedMs: entry.Played.Milliseconds()}
			if !entry.LastPlayedAt.IsZero() {
				item.LastPlayedAtMs = entry.LastPlayedAt.UnixMilli()
			}

			out.Playtime[id] = item
		}
	}

	return out, nil
}

// RefreshSteamLibrary asks Steam again which games the logged-in player owns.
func (a *hubGameAPI) RefreshSteamLibrary(ctx context.Context, _ *pb.RefreshSteamLibraryRequest) (*pb.SteamLibrary, error) {
	player, err := a.play.VerifyPlayer(ctx, playerCredentials(ctx))
	if err != nil {
		if refused := authError(err); refused != nil {
			return nil, refused
		}

		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	if a.play.Mode() != play.ModeSteam {
		return nil, ErrInvalidRequest.WithGRPCCode(codes.FailedPrecondition)
	}

	return a.steamLibrary(ctx, &player, true)
}

func (a *hubGameAPI) Register(server *grpc.Server) {
	pb.RegisterGameLibraryServer(server, a)
}

func (a *hubGameAPI) Game(ctx context.Context, req *pb.GameRequest) (*pb.GameResponse, error) {
	player, err := a.viewer(ctx)
	if err != nil {
		return nil, err
	}

	if validateErr := req.Validate(); validateErr != nil {
		return nil, ErrGameNotFound.WithGRPCCode(codes.InvalidArgument)
	}

	game, err := a.library.Game(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, library.ErrGameNotFound) {
			return nil, ErrGameNotFound.WithGRPCCode(codes.NotFound)
		}

		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	steam, err := a.steamLibrary(ctx, player, false)
	if err != nil {
		return nil, err
	}

	out := &pb.GameResponse{Game: FromGameToProto(game), Mode: toProtoMode(a.play.Mode()), Steam: steam}
	if req.GetIncludeAchievements() {
		if stats := a.play.PlayerAchievements(ctx, *player, game, steam.GetOwnedGameIds()); stats != nil {
			out.Achievements = &pb.SteamAchievements{Total: stats.Total, Unlocked: stats.Unlocked}
			for _, item := range stats.Items {
				out.Achievements.Items = append(out.Achievements.Items, &pb.SteamAchievement{
					Name:        item.Name,
					Description: item.Description,
					Unlocked:    item.Unlocked,
					UnlockedAt:  item.UnlockedAt,
					Icon:        item.Icon,
					IconLocked:  item.IconLocked,
					Rarity:      item.Rarity,
				})
			}
		}
	}

	return out, nil
}

func (a *hubGameAPI) GamesLibrary(ctx context.Context, req *pb.GamesLibraryRequest) (*pb.GamesLibraryResponse, error) {
	player, err := a.viewer(ctx)
	if err != nil {
		return nil, err
	}

	games, err := a.library.GamesLibrary(ctx)
	if err != nil {
		return nil, err
	}

	steam, err := a.steamLibrary(ctx, player, false)
	if err != nil {
		return nil, err
	}

	return &pb.GamesLibraryResponse{Games: FromGamesToProto(games), Mode: toProtoMode(a.play.Mode()), Steam: steam}, nil
}
