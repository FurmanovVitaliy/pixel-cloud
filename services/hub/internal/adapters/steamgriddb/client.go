// Package steamgriddb fetches transparent game title logos from the SteamGridDB API v2.
package steamgriddb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
)

// DefaultBaseURL is the SteamGridDB API host.
const DefaultBaseURL = "https://www.steamgriddb.com"

const (
	maxResponseBytes = 4 << 20
	logoQuery        = "?styles=official,white,custom&types=static&nsfw=false&humor=false&epilepsy=false"
)

// Client calls SteamGridDB v2 with a Bearer API key.
type Client struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// New creates a SteamGridDB API v2 client.
func New(baseURL, apiKey string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		client:  &http.Client{Timeout: timeout},
	}
}

type logoItem struct {
	Style     string `json:"style"`
	Mime      string `json:"mime"`
	Language  string `json:"language"`
	URL       string `json:"url"`
	Width     int    `json:"width"`
	Score     int    `json:"score"`
	Upvotes   int    `json:"upvotes"`
	Downvotes int    `json:"downvotes"`
	NSFW      bool   `json:"nsfw"`
	Humor     bool   `json:"humor"`
	Epilepsy  bool   `json:"epilepsy"`
}

type logosResponse struct {
	Success bool       `json:"success"`
	Data    []logoItem `json:"data"`
}

type searchItem struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Verified bool   `json:"verified"`
}

type searchResponse struct {
	Success bool         `json:"success"`
	Data    []searchItem `json:"data"`
}

// LogoForSteamApp returns the best transparent logo URL for a Steam app id, or "" when none exists.
func (c *Client) LogoForSteamApp(ctx context.Context, appID uint32) (string, error) {
	if appID == 0 {
		return "", nil
	}

	var resp logosResponse

	found, err := c.getJSON(ctx, "/api/v2/logos/steam/"+strconv.FormatUint(uint64(appID), 10)+logoQuery, &resp)
	if err != nil || !found || !resp.Success {
		return "", err
	}

	return pickLogo(resp.Data), nil
}

// LogoForName searches SteamGridDB by game title and returns its best logo URL, or "" when none exists.
func (c *Client) LogoForName(ctx context.Context, name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", nil
	}

	var search searchResponse

	found, err := c.getJSON(ctx, "/api/v2/search/autocomplete/"+url.PathEscape(trimmed), &search)
	if err != nil || !found || !search.Success || len(search.Data) == 0 {
		return "", err
	}

	gameID := pickGameID(trimmed, search.Data)
	if gameID == 0 {
		return "", nil
	}

	var logos logosResponse

	found, err = c.getJSON(ctx, "/api/v2/logos/game/"+strconv.Itoa(gameID)+logoQuery, &logos)
	if err != nil || !found || !logos.Success {
		return "", err
	}

	return pickLogo(logos.Data), nil
}

func (c *Client) getJSON(ctx context.Context, path string, out any) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, http.NoBody)
	if err != nil {
		return false, err
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("steamgriddb answered %s", resp.Status)
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
		return false, fmt.Errorf("steamgriddb answer: %w", err)
	}

	return true, nil
}

func pickGameID(name string, items []searchItem) int {
	for _, item := range items {
		if strings.EqualFold(item.Name, name) && item.ID > 0 {
			return item.ID
		}
	}

	for _, item := range items {
		if item.Verified && item.ID > 0 {
			return item.ID
		}
	}

	return items[0].ID
}

// pickLogo chooses a crisp, static, non-NSFW transparent logo suited for a dark UI:
// official first, then white, then custom; English/neutral over localized; highest score and width.
func pickLogo(items []logoItem) string {
	var best *logoItem

	for i := range items {
		item := &items[i]
		if item.URL == "" || item.NSFW || item.Humor || item.Epilepsy {
			continue
		}

		if item.Mime != "" && item.Mime != "image/png" && item.Mime != "image/webp" {
			continue
		}

		if best == nil || betterLogo(item, best) {
			best = item
		}
	}

	if best == nil {
		return ""
	}

	return best.URL
}

func styleRank(style string) int {
	switch style {
	case "official":
		return 3
	case "white":
		return 2
	case "custom":
		return 1
	default:
		return 0
	}
}

func langRank(lang string) int {
	if lang == "" || strings.EqualFold(lang, "en") {
		return 1
	}

	return 0
}

func netScore(item *logoItem) int {
	if item.Score != 0 {
		return item.Score
	}

	return item.Upvotes - item.Downvotes
}

func betterLogo(a, b *logoItem) bool {
	if ra, rb := styleRank(a.Style), styleRank(b.Style); ra != rb {
		return ra > rb
	}

	if la, lb := langRank(a.Language), langRank(b.Language); la != lb {
		return la > lb
	}

	if sa, sb := netScore(a), netScore(b); sa != sb {
		return sa > sb
	}

	return a.Width > b.Width
}

// SteamCatalog decorates a Steam catalog to populate each game's Logo URL via SteamGridDB.
type SteamCatalog struct {
	Next   library.SteamCatalog
	Client *Client
	Log    *slog.Logger
}

// DescribeApp delegates to Next and fills game.Logo from SteamGridDB when empty.
func (s SteamCatalog) DescribeApp(ctx context.Context, appID uint32) (library.Game, bool, error) {
	game, found, err := s.Next.DescribeApp(ctx, appID)
	if err != nil || !found || game.Logo != "" || s.Client == nil {
		return game, found, err
	}

	logo, logoErr := s.Client.LogoForSteamApp(ctx, appID)
	if logoErr != nil {
		if s.Log != nil {
			s.Log.WarnContext(ctx, "SteamGridDB logo lookup failed, continuing without logo",
				slog.Uint64("steam_app_id", uint64(appID)), slog.Any("error", logoErr))
		}

		return game, true, nil
	}

	if logo == "" && game.Name != "" {
		if byName, nameErr := s.Client.LogoForName(ctx, game.Name); nameErr == nil {
			logo = byName
		}
	}

	game.Logo = logo

	return game, true, nil
}

// GameCatalog decorates a name-based catalog to populate each game's Logo URL via SteamGridDB.
type GameCatalog struct {
	Next   library.GameCatalog
	Client *Client
	Log    *slog.Logger
}

// Describe delegates to Next and fills game.Logo from SteamGridDB when empty.
func (g GameCatalog) Describe(ctx context.Context, names ...string) (library.Game, bool, error) {
	game, found, err := g.Next.Describe(ctx, names...)
	if err != nil || !found || game.Logo != "" || g.Client == nil {
		return game, found, err
	}

	logo, logoErr := g.Client.LogoForName(ctx, game.Name)
	if logoErr != nil {
		if g.Log != nil {
			g.Log.WarnContext(ctx, "SteamGridDB logo lookup failed, continuing without logo",
				slog.String("game", game.Name), slog.Any("error", logoErr))
		}

		return game, true, nil
	}

	game.Logo = logo

	return game, true, nil
}
