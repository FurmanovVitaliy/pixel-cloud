// Package igdb describes the games stations bring after IGDB.
package igdb

import (
	"context"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"

	igdbClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/igdb"
	igdbLib "github.com/Henry-Sarabia/igdb/v2"
)

// Limits caps the media taken for one game.
type Limits struct {
	Screenshots int
	Artworks    int
	Videos      int
}

// Catalog implements library.GameCatalog over IGDB.
type Catalog struct {
	log    *slog.Logger
	client igdbClient.IGDBClient
	limits Limits
}

// NewCatalog creates a Catalog backed by the given IGDB client.
func NewCatalog(log *slog.Logger, client igdbClient.IGDBClient, limits Limits) *Catalog {
	return &Catalog{log: log, client: client, limits: limits}
}

// searchLimit is how many of IGDB's results for one name are considered.
const searchLimit = 10

// find searches IGDB by each of the station's names and returns the result the names mean
// (pick), or nil. A failed search fails the lookup only when the others found no match.
func (c *Catalog) find(ctx context.Context, names []string) (*igdbLib.Game, error) {
	var (
		results []*igdbLib.Game
		titles  []string
		failed  error
	)

	for _, name := range names {
		if name == "" {
			continue
		}

		games, err := c.client.SearchByName(ctx, name, searchLimit)
		if err != nil {
			failed = err
			continue
		}

		for _, game := range games {
			results = append(results, game)
			titles = append(titles, game.Name)
		}
	}

	if i, ok := pick(names, titles); ok {
		return results[i], nil
	}

	return nil, failed
}

// Describe finds the game by the names the station gives it: the same game under its file's
// and its folder's name.
func (c *Catalog) Describe(ctx context.Context, names ...string) (library.Game, bool, error) {
	found, err := c.find(ctx, names)
	if err != nil || found == nil {
		return library.Game{}, false, err
	}

	return c.describe(ctx, found, true)
}

// DescribeSteamApp finds the game IGDB links to the Steam app id. The Steam store
// has the game's screenshots, so only IGDB's artworks are taken for the gallery.
func (c *Catalog) DescribeSteamApp(ctx context.Context, appID uint32) (library.Game, bool, error) {
	found, err := c.client.GetBySteamAppID(ctx, appID)
	if err != nil || found == nil {
		return library.Game{}, false, err
	}

	return c.describe(ctx, found, false)
}

// describe makes the found game the library's. The name, link, rating, summary and year come
// with the search; the rest are separate requests, and a failed one leaves its field empty
// rather than losing the game.
func (c *Catalog) describe(ctx context.Context, found *igdbLib.Game, withScreenshots bool) (library.Game, bool, error) {
	log := c.log.With(slog.String("op", "igdb.Catalog.describe"))

	game := library.Game{
		Name:    found.Name,
		URL:     found.URL,
		Rating:  float32(found.TotalRating),
		Summary: found.Summary,
	}
	if found.FirstReleaseDate != 0 {
		game.ReleaseDate = int32(time.Unix(int64(found.FirstReleaseDate), 0).Year()) //nolint:gosec // a year fits in int32
	}

	// The rest are many requests; a station gone meanwhile stops them.
	if err := ctx.Err(); err != nil {
		return library.Game{}, false, err
	}

	if poster, err := c.client.GetPosterURL(ctx, found); err != nil {
		log.WarnContext(ctx, "failed to get the poster", slog.Any("error", err))
	} else {
		game.Poster = poster
	}

	// Media that cannot be fetched is left out: it is not a reason to lose the game.
	var screenshots []string
	if withScreenshots {
		screenshots, _ = c.client.GetScreenshotURLs(ctx, found, c.limits.Screenshots)
	}

	artworks, _ := c.client.GetArtworkURLs(ctx, found, c.limits.Artworks)
	screenshots = append(screenshots, artworks...)
	game.Screenshots = screenshots

	if err := ctx.Err(); err != nil {
		return library.Game{}, false, err
	}

	game.Trailers, _ = c.client.GetVideoURLs(ctx, found, c.limits.Videos)
	game.Genres, _ = c.client.GetGenres(ctx, found)
	game.Developer, game.Publisher, _ = c.client.GetDevAndPub(ctx, found)
	game.AgeRating, _ = c.client.GetRatingPEGI(ctx, found)
	game.TimeToBeat.Main, game.TimeToBeat.Extras, game.TimeToBeat.Complete = c.client.GetTimeToBeat(ctx, found.ID)

	return game, true, nil
}
