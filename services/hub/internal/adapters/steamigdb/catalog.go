// Package steamigdb describes Steam games after the Steam store and fills the card in from
// IGDB, found by the game's Steam app id.
package steamigdb

import (
	"context"
	"log/slog"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
)

// Store describes a Steam game by its app id: the Steam store.
type Store interface {
	DescribeApp(ctx context.Context, appID uint32) (game library.Game, found bool, err error)
}

// Extras describes the game a catalog links to the Steam app id: IGDB.
type Extras interface {
	DescribeSteamApp(ctx context.Context, appID uint32) (game library.Game, found bool, err error)
}

// Catalog implements library.SteamCatalog over the store and IGDB.
type Catalog struct {
	log    *slog.Logger
	store  Store
	extras Extras
}

// NewCatalog describes games after store and fills their cards in from extras.
func NewCatalog(log *slog.Logger, store Store, extras Extras) *Catalog {
	return &Catalog{log: log, store: store, extras: extras}
}

// DescribeApp answers as the store does; a game of the store gets IGDB's trailers, rating,
// age rating and artworks, and IGDB's fields where the store's are empty. IGDB failing or not
// knowing the game leaves the store's card.
func (c *Catalog) DescribeApp(ctx context.Context, appID uint32) (library.Game, bool, error) {
	game, found, err := c.store.DescribeApp(ctx, appID)
	if err != nil || !found {
		return game, found, err
	}

	extra, extraFound, err := c.extras.DescribeSteamApp(ctx, appID)
	switch {
	case err != nil:
		c.log.WarnContext(ctx, "IGDB is unavailable, the card is the Steam store's",
			slog.Int("steam_app_id", int(appID)), slog.Any("error", err))

		return game, true, nil
	case !extraFound:
		return game, true, nil
	}

	return merge(game, extra), true, nil
}

// merge: the store's text and cover stand, IGDB's fill what the store left empty; the rating,
// age rating and trailers are IGDB's when it has them; the gallery is the store's, then IGDB's
// artworks.
func merge(steam, igdb library.Game) library.Game {
	game := steam
	game.TimeToBeat = igdb.TimeToBeat

	fill(&game.Name, igdb.Name)
	fill(&game.URL, igdb.URL)
	fill(&game.Poster, igdb.Poster)
	fill(&game.Logo, igdb.Logo)
	fill(&game.Summary, igdb.Summary)
	fill(&game.Developer, igdb.Developer)
	fill(&game.Publisher, igdb.Publisher)

	if len(game.Genres) == 0 {
		game.Genres = igdb.Genres
	}

	if game.ReleaseDate == 0 {
		game.ReleaseDate = igdb.ReleaseDate
	}

	if igdb.Rating > 0 {
		game.Rating = igdb.Rating
	}

	// The IGDB client says "unknown" for a game without a PEGI rating.
	if igdb.AgeRating != "" && igdb.AgeRating != "unknown" {
		game.AgeRating = igdb.AgeRating
	}

	if len(igdb.Trailers) > 0 {
		game.Trailers = igdb.Trailers
	}

	game.Screenshots = append(append([]string(nil), steam.Screenshots...), igdb.Screenshots...)

	return game
}

func fill(field *string, value string) {
	if *field == "" {
		*field = value
	}
}
