//nolint:staticcheck // ST1003: MixedCaps package name; rename deferred to a cross-module pass
package igdbClient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Henry-Sarabia/igdb/v2"
)

// Client is an IGDB API client bounded by a query timeout.
type Client struct {
	client *igdb.Client
	config *Config
	// For the queries the library cannot make: its types lack IGDB's newer fields.
	http *http.Client
	api  string
}

// igdbAPI is IGDB's API root.
const igdbAPI = "https://api.igdb.com/v4/"

// Config holds the IGDB API credentials and the query timeout.
type Config struct {
	ClientID     string
	APIToken     string
	QueryTimeout time.Duration // Query timeout
}

// IGDBClient is the interface the services use to look up games.
type IGDBClient interface {
	GetOneByName(ctx context.Context, name string) (*igdb.Game, error)
	SearchByName(ctx context.Context, name string, limit int) ([]*igdb.Game, error)
	GetBySteamAppID(ctx context.Context, appID uint32) (*igdb.Game, error)
	GetPosterURL(ctx context.Context, game *igdb.Game) (string, error)
	GetVideoURLs(ctx context.Context, game *igdb.Game, limit int) ([]string, error)
	GetScreenshotURLs(ctx context.Context, game *igdb.Game, limit int) ([]string, error)
	GetArtworkURLs(ctx context.Context, game *igdb.Game, limit int) ([]string, error)
	GetGenres(ctx context.Context, game *igdb.Game) ([]string, error)
	GetDevAndPub(ctx context.Context, game *igdb.Game) (string, string, error)
	GetRatingPEGI(ctx context.Context, game *igdb.Game) (string, error)
	GetTimeToBeat(ctx context.Context, gameID int) (main, extras, complete uint32)
}

// New creates an IGDB client and verifies the connection with a test search.
func New(ctx context.Context, config *Config) (IGDBClient, error) {
	const op = "igdbClient.New"

	log := slog.Default().With(slog.String("operation", op))

	// The library takes no context: QueryTimeout bounds each request through the HTTP client.
	httpClient := &http.Client{Timeout: config.QueryTimeout}
	client := igdb.NewClient(config.ClientID, config.APIToken, httpClient)

	_, err := client.Games.Search("test", igdb.SetLimit(1))
	if err != nil {
		log.ErrorContext(ctx, "failed to connect to IGDB", slog.Any("error", err))
		return nil, err
	}

	log.InfoContext(ctx, "successfully connected to IGDB ")

	return &Client{
		client: client,
		config: config,
		http:   httpClient,
		api:    igdbAPI,
	}, nil
}

// GetOneByName returns the first game IGDB finds by the name.
func (c *Client) GetOneByName(ctx context.Context, name string) (*igdb.Game, error) {
	games, err := c.search(ctx, name, 1)
	if err != nil || len(games) == 0 {
		return nil, err
	}

	gameData := games[0]

	return gameData, nil
}

// SearchByName returns up to limit games IGDB finds by the name, in IGDB's order; none is not
// an error.
func (c *Client) SearchByName(ctx context.Context, name string, limit int) ([]*igdb.Game, error) {
	games, err := c.search(ctx, name, limit)
	if errors.Is(err, igdb.ErrNoResults) {
		return nil, nil
	}

	return games, err
}

// gameFields are the fields of a game the services describe it by.
var gameFields = []string{"cover", "name", "url", "total_rating", "summary", "videos", "first_release_date", "screenshots", "artworks", "genres", "age_ratings", "involved_companies"}

// steamSource is IGDB's external_game_source of Steam; the older category field is no longer
// answered.
const steamSource = "1"

// GetBySteamAppID returns the game IGDB links to the Steam app id; none is not an error. The
// game is taken as linked, without the search's filters on rating and cover.
func (c *Client) GetBySteamAppID(ctx context.Context, appID uint32) (*igdb.Game, error) {
	_, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	links, err := c.client.ExternalGames.Index(
		igdb.SetFields("game"),
		igdb.SetFilter("uid", igdb.OpEquals, strconv.Quote(strconv.FormatUint(uint64(appID), 10))),
		igdb.SetFilter("external_game_source", igdb.OpEquals, steamSource),
		igdb.SetLimit(1),
	)
	if errors.Is(err, igdb.ErrNoResults) || (err == nil && (len(links) == 0 || links[0].Game == 0)) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	game, err := c.client.Games.Get(links[0].Game, igdb.SetFields(gameFields...))
	if errors.Is(err, igdb.ErrNoResults) {
		return nil, nil
	}

	return game, err
}

func (c *Client) search(ctx context.Context, name string, limit int) ([]*igdb.Game, error) {
	_, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	return c.client.Games.Search(
		name,
		igdb.SetFields(gameFields...),
		igdb.SetFilter("cover", igdb.OpNotEquals, "null"),
		igdb.SetFilter("version_parent", igdb.OpEquals, "null"),
		igdb.SetFilter("rating", igdb.OpGreaterThan, "20"),
		igdb.SetFilter("external_games", igdb.OpNotEquals, "null"),
		igdb.SetLimit(limit),
	)
}

// GetPosterURL returns the URL of the game's 1080p cover image.
func (c *Client) GetPosterURL(ctx context.Context, game *igdb.Game) (string, error) {
	_, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	cover, err := c.client.Covers.Get(game.Cover, igdb.SetFields("image_id"))
	if err != nil {
		return "", err
	}

	coverURL, err := cover.SizedURL(igdb.Size1080p, 1)
	if err != nil {
		return "", err
	}

	return coverURL, nil
}

// GetVideoURLs returns up to max trailer URLs of the game.
func (c *Client) GetVideoURLs(ctx context.Context, game *igdb.Game, limit int) ([]string, error) {
	_, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	videosURLs := []string{}

	if len(game.Videos) > 0 {
		localVideos := []string{}

		count := min(limit, len(game.Videos))
		for i := range count {
			v := game.Videos[i]

			video, err := c.client.GameVideos.Get(v, igdb.SetFields("name", "video_id"))
			if err != nil {
				continue
			}

			if video.Name == "Trailer" {
				localVideos = append(localVideos, "https://www.youtube.com/watch?v="+video.VideoID)
			}
		}

		videosURLs = localVideos
	}

	return videosURLs, nil
}

// GetScreenshotURLs returns up to max screenshot URLs of the game.
//
//nolint:dupl // mirrors GetVideoURLs
func (c *Client) GetScreenshotURLs(ctx context.Context, game *igdb.Game, limit int) ([]string, error) {
	_, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	screenshotsURLs := []string{}

	if len(game.Screenshots) > 0 {
		localScreenshots := []string{}

		count := min(limit, len(game.Screenshots))
		for i := range count {
			s := game.Screenshots[i]

			screenshot, err := c.client.Screenshots.Get(s, igdb.SetFields("url"))
			if err != nil {
				continue
			}

			localScreenshots = append(localScreenshots, screenshot.URL)
		}

		screenshotsURLs = localScreenshots
	}

	return screenshotsURLs, nil
}

// GetArtworkURLs returns up to max artwork URLs of the game.
//
//nolint:dupl // mirrors GetVideoURLs
func (c *Client) GetArtworkURLs(ctx context.Context, game *igdb.Game, limit int) ([]string, error) {
	_, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	artworksURLs := []string{}

	if len(game.Artworks) > 0 {
		localArtworks := []string{}

		count := min(limit, len(game.Artworks))
		for i := range count {
			a := game.Artworks[i]

			artwork, err := c.client.Artworks.Get(a, igdb.SetFields("url"))
			if err != nil {
				continue
			}

			localArtworks = append(localArtworks, artwork.URL)
		}

		artworksURLs = localArtworks
	}

	return artworksURLs, nil
}

// GetGenres returns the names of the game's genres.
func (c *Client) GetGenres(ctx context.Context, game *igdb.Game) ([]string, error) {
	_, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	genres := []string{}

	for _, g := range game.Genres {
		genre, err := c.client.Genres.Get(g, igdb.SetFields("name"))
		if err != nil {
			continue
		}

		genres = append(genres, genre.Name)
	}

	return genres, nil
}

// GetDevAndPub returns the developer and publisher names of the game.
func (c *Client) GetDevAndPub(ctx context.Context, game *igdb.Game) (string, string, error) {
	_, cancel := context.WithTimeout(ctx, c.config.QueryTimeout)
	defer cancel()

	developer, publisher := "unknown", "unknown"

	if len(game.InvolvedCompanies) > 0 {
		for _, i := range game.InvolvedCompanies {
			company, err := c.client.InvolvedCompanies.Get(i, igdb.SetFields("company", "developer", "publisher"))
			if err != nil {
				continue
			}

			companyInfo, err := c.client.Companies.Get(company.Company, igdb.SetFields("name"))
			if err != nil {
				continue
			}

			if company.Developer {
				developer = companyInfo.Name
			}

			if company.Publisher {
				publisher = companyInfo.Name
			}
		}
	}

	return developer, publisher, nil
}

// pegiOrganization is PEGI in IGDB's age_rating_organizations.
const pegiOrganization = 2

// unknown is what a game without the value gets.
const unknown = "unknown"

// GetRatingPEGI returns the PEGI age rating of the game, "unknown" without one. IGDB names the
// organization and the rating in organization and rating_category now; the category and rating
// fields the library reads are gone.
func (c *Client) GetRatingPEGI(ctx context.Context, game *igdb.Game) (string, error) {
	if len(game.AgeRatings) == 0 {
		return unknown, nil
	}

	ids := make([]string, 0, len(game.AgeRatings))
	for _, id := range game.AgeRatings {
		ids = append(ids, strconv.Itoa(id))
	}

	query := fmt.Sprintf("fields rating_category.rating; where id = (%s) & organization = %d; limit 10;",
		strings.Join(ids, ","), pegiOrganization)

	var ratings []struct {
		Category struct {
			Rating string `json:"rating"`
		} `json:"rating_category"`
	}
	if err := c.query(ctx, "age_ratings", query, &ratings); err != nil {
		return unknown, err
	}

	for _, r := range ratings {
		if age := pegiAge(r.Category.Rating); age != "" {
			return age, nil
		}
	}

	return unknown, nil
}

// pegiAge turns IGDB's PEGI rating ("12"; "Twelve" in the older enum) into the age shown.
func pegiAge(rating string) string {
	words := map[string]string{"three": "3+", "seven": "7+", "twelve": "12+", "sixteen": "16+", "eighteen": "18+"}
	if age, ok := words[strings.ToLower(strings.TrimSpace(rating))]; ok {
		return age
	}

	digits := strings.TrimFunc(rating, func(r rune) bool { return r < '0' || r > '9' })
	if age, ok := map[string]string{"3": "3+", "7": "7+", "12": "12+", "16": "16+", "18": "18+"}[digits]; ok {
		return age
	}

	return ""
}

// query asks an IGDB endpoint in its own query language and decodes the answer into result.
func (c *Client) query(ctx context.Context, endpoint, body string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api+endpoint, strings.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Client-ID", c.config.ClientID)
	req.Header.Set("Authorization", "Bearer "+c.config.APIToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("igdb %s: %s", endpoint, resp.Status)
	}

	return json.NewDecoder(resp.Body).Decode(result)
}
