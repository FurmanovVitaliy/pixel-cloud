// Package steamstore describes Steam games by their app id after the Steam store.
package steamstore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
)

// DefaultBaseURL is the Steam store; the store's appdetails needs no key.
const DefaultBaseURL = "https://store.steampowered.com"

// DefaultCoverBaseURL is Steam's image server.
const DefaultCoverBaseURL = "https://cdn.akamai.steamstatic.com"

// maxScreenshots is the most screenshots taken for one game.
const maxScreenshots = 5

// maxResponseBytes caps the store's answer for one game.
const maxResponseBytes = 4 << 20

// Catalog implements library.SteamCatalog over the store's appdetails.
type Catalog struct {
	baseURL      string
	apiBaseURL   string
	coverBaseURL string
	language     string
	client       *http.Client
}

// NewCatalog asks the store at baseURL, in language (the store's name for it, as "english").
func NewCatalog(baseURL, language string, timeout time.Duration) *Catalog {
	return &Catalog{
		baseURL: baseURL, apiBaseURL: DefaultAPIBaseURL, coverBaseURL: DefaultCoverBaseURL,
		language: language, client: &http.Client{Timeout: timeout},
	}
}

// appDetails is the part of the store's answer the library keeps.
type appDetails struct {
	Success bool `json:"success"`
	Data    struct {
		Type             string          `json:"type"`
		Name             string          `json:"name"`
		RequiredAge      any             `json:"required_age"`
		Ratings          json.RawMessage `json:"ratings"`
		ShortDescription string          `json:"short_description"`
		HeaderImage      string          `json:"header_image"`
		Developers       []string        `json:"developers"`
		Publishers       []string        `json:"publishers"`
		Metacritic       struct {
			Score int `json:"score"`
		} `json:"metacritic"`
		Genres []struct {
			Description string `json:"description"`
		} `json:"genres"`
		Screenshots []struct {
			PathFull string `json:"path_full"`
		} `json:"screenshots"`
		ReleaseDate struct {
			Date string `json:"date"`
		} `json:"release_date"`
	} `json:"data"`
}

// DescribeApp returns the game of the app id. found is false when the store has no such app
// or the app is not a game (a tool, a soundtrack, a demo).
func (c *Catalog) DescribeApp(ctx context.Context, appID uint32) (library.Game, bool, error) {
	id := strconv.FormatUint(uint64(appID), 10)
	query := url.Values{"appids": {id}, "l": {c.language}}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/appdetails?"+query.Encode(), http.NoBody)
	if err != nil {
		return library.Game{}, false, err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return library.Game{}, false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return library.Game{}, false, fmt.Errorf("steam store answered %s", resp.Status)
	}

	var answer map[string]appDetails
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&answer); err != nil {
		return library.Game{}, false, fmt.Errorf("steam store answer: %w", err)
	}

	details, ok := answer[id]
	if !ok || !details.Success || details.Data.Type != "game" || details.Data.Name == "" {
		return library.Game{}, false, nil
	}

	game := toGame(appID, details)
	game.Poster = c.portraitCover(ctx, appID)

	if game.Rating == 0 {
		game.Rating = c.reviews(ctx, appID)
	}

	return game, true, nil
}

var yearPattern = regexp.MustCompile(`\b(19|20)\d{2}\b`)

func toGame(appID uint32, details appDetails) library.Game {
	data := details.Data

	game := library.Game{
		Name: data.Name,
		URL:  "https://store.steampowered.com/app/" + strconv.FormatUint(uint64(appID), 10),
		// The store's header image, wide, goes first among the screenshots for the game's banner;
		// the poster is the portrait cover (portraitCover).
		Summary:    data.ShortDescription,
		Rating:     float32(data.Metacritic.Score),
		AgeRating:  ageRating(data.RequiredAge),
		SteamAppID: appID,
	}
	if game.AgeRating == "" {
		game.AgeRating = boardAge(data.Ratings)
	}

	if len(data.Developers) > 0 {
		game.Developer = data.Developers[0]
	}

	if len(data.Publishers) > 0 {
		game.Publisher = data.Publishers[0]
	}

	for _, genre := range data.Genres {
		game.Genres = append(game.Genres, genre.Description)
	}

	if data.HeaderImage != "" {
		game.Screenshots = append(game.Screenshots, data.HeaderImage)
	}

	for _, shot := range data.Screenshots {
		if len(game.Screenshots) == maxScreenshots {
			break
		}

		game.Screenshots = append(game.Screenshots, shot.PathFull)
	}
	// The store writes the date in the language of the request; only its year is kept.
	if year := yearPattern.FindString(data.ReleaseDate.Date); year != "" {
		y, _ := strconv.Atoi(year)
		//nolint:gosec // G109: a year fits int32
		game.ReleaseDate = int32(y)
	}

	return game
}

// ageRating: the store sends required_age as a number or a string; 0 is no limit.
func ageRating(value any) string {
	var age int

	switch v := value.(type) {
	case float64:
		age = int(v)
	case string:
		age, _ = strconv.Atoi(v)
	}

	if age <= 0 {
		return ""
	}

	return strconv.Itoa(age) + "+"
}

// portraitCover is the 600×900 cover of the app on Steam's image server: the cover Steam's
// own library shows, for the library's portrait cards. Old apps may have none, and new ones keep
// theirs under hashed paths the store's answer does not give; without one at the plain path the
// poster is empty, for another catalog's to take its place. An image server that
// cannot tell keeps the plain path.
func (c *Catalog) portraitCover(ctx context.Context, appID uint32) string {
	cover := c.coverBaseURL + "/steam/apps/" + strconv.FormatUint(uint64(appID), 10) + "/library_600x900.jpg"

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, cover, http.NoBody)
	if err != nil {
		return cover
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return cover
	}

	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden {
		return ""
	}

	return cover
}
