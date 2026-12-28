package grpcapi

import (
	pbGame "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/game"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
)

// FromGameToProto converts a domain game to its protobuf representation.
func FromGameToProto(game library.Game) *pbGame.GameInfo {
	out := &pbGame.GameInfo{
		Id:          game.ID,
		Name:        game.Name,
		Url:         game.URL,
		PosterUrl:   game.Poster,
		Platform:    game.Platform,
		Rating:      game.Rating,
		Summary:     game.Summary,
		Trailers:    game.Trailers,
		Screenshots: game.Screenshots,
		Genres:      game.Genres,
		ReleaseDate: game.ReleaseDate,
		AgeRating:   game.AgeRating,
		Publisher:   game.Publisher,
		Developer:   game.Developer,
		SteamAppId:  game.SteamAppID,
		LogoUrl:     game.Logo,
	}
	if t := game.TimeToBeat; t != (library.TimeToBeat{}) {
		out.TimeToBeat = &pbGame.TimeToBeat{MainSeconds: t.Main, ExtrasSeconds: t.Extras, CompleteSeconds: t.Complete}
	}

	return out
}

// FromGamesToProto converts a slice of domain games to protobuf messages.
func FromGamesToProto(games []library.Game) []*pbGame.GameInfo {
	protoGames := make([]*pbGame.GameInfo, len(games))
	for i := range games {
		protoGames[i] = FromGameToProto(games[i])
	}

	return protoGames
}
