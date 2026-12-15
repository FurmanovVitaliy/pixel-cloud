// Package imagecheck takes out of a game's card the pictures not worth showing: a shot of low
// resolution, or one frame of a single color (a white or black screen). The card is checked
// once, when a catalog describes the game, so such a picture never reaches a page.
package imagecheck

import (
	"bufio"
	"bytes"
	"context"
	"image"
	_ "image/jpeg" // the catalogs' shots are JPEG and PNG
	_ "image/png"
	"io"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
)

const (
	// minWidth, minHeight: a shot smaller than this is blurred on the game page's 16:9 frame.
	minWidth  = 960
	minHeight = 540
	// flatSpread: a picture whose brightness spreads less than this (of 255) is one color.
	flatSpread = 6.0
	// samples per side of the grid the color is read on.
	samples = 32
	timeout = 10 * time.Second
	// maxBytes, maxPixels: the most of a picture read for its color.
	maxBytes  = 16 << 20
	maxPixels = 40_000_000
)

// igdbSize is the size part of an IGDB image URL: /t_thumb/.
var igdbSize = regexp.MustCompile(`/t_[a-z0-9_]+/`)

// Checker fetches pictures and tells the worthy ones.
type Checker struct {
	log    *slog.Logger
	client *http.Client
}

// New creates a Checker that logs the pictures it leaves out to log.
func New(log *slog.Logger) *Checker {
	return &Checker{log: log, client: &http.Client{Timeout: timeout}}
}

// Filter keeps the game's screenshots that are large enough and not of one color, in their
// order, and clears a poster of one color. A picture that cannot be fetched or read is kept:
// the check is not a reason to lose a card's picture when a network is out.
func (c *Checker) Filter(ctx context.Context, game library.Game) library.Game {
	keep := make([]bool, len(game.Screenshots))

	var wg sync.WaitGroup
	for i, url := range game.Screenshots {
		wg.Go(func() {
			keep[i] = c.worthy(ctx, url, true)
		})
	}

	posterOK := true
	if game.Poster != "" {
		posterOK = c.worthy(ctx, game.Poster, false)
	}

	wg.Wait()

	shots := make([]string, 0, len(game.Screenshots))
	for i, url := range game.Screenshots {
		if keep[i] {
			shots = append(shots, url)
		}
	}

	if dropped := len(game.Screenshots) - len(shots); dropped > 0 || !posterOK {
		c.log.InfoContext(ctx, "pictures of low resolution or one color are left out",
			slog.String("game", game.Name), slog.Int("screenshots", dropped), slog.Bool("poster", !posterOK))
	}

	game.Screenshots = shots
	if !posterOK {
		game.Poster = ""
	}

	return game
}

// worthy: sized asks for the resolution too (a screenshot); a poster is checked for color only.
func (c *Checker) worthy(ctx context.Context, url string, sized bool) bool {
	full, small := sources(url)
	if sized {
		w, h, ok := c.size(ctx, full)
		if ok && (w < minWidth || h < minHeight) {
			return false
		}
	}

	img, ok := c.decode(ctx, small)

	return !ok || !flat(img)
}

// sources: the URL the resolution is read from and the one the color is read from. An IGDB
// URL names its size: the original tells the resolution, a small copy is enough for the color.
func sources(url string) (full, small string) {
	if strings.HasPrefix(url, "//") {
		url = "https:" + url
	}

	if !igdbSize.MatchString(url) {
		return url, url
	}

	return igdbSize.ReplaceAllString(url, "/t_original/"), igdbSize.ReplaceAllString(url, "/t_screenshot_med/")
}

func (c *Checker) get(ctx context.Context, url string) (*http.Response, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, false
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, false
	}

	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, false
	}

	return resp, true
}

// size reads only the picture's header, not the whole original.
func (c *Checker) size(ctx context.Context, url string) (w, h int, ok bool) {
	resp, ok := c.get(ctx, url)
	if !ok {
		return 0, 0, false
	}
	defer func() { _ = resp.Body.Close() }()

	cfg, _, err := image.DecodeConfig(bufio.NewReader(resp.Body))
	if err != nil {
		return 0, 0, false
	}

	return cfg.Width, cfg.Height, true
}

func (c *Checker) decode(ctx context.Context, url string) (image.Image, bool) {
	resp, ok := c.get(ctx, url)
	if !ok {
		return nil, false
	}
	defer func() { _ = resp.Body.Close() }()

	// A picture is read whole only within maxBytes and maxPixels: a huge or crafted file does not
	// take the hub's memory.
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return nil, false
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width*cfg.Height > maxPixels {
		return nil, false
	}

	img, _, err := image.Decode(bytes.NewReader(data))

	return img, err == nil
}

// flat: the spread of brightness over a grid of points is that of one color.
func flat(img image.Image) bool {
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return true
	}

	var sum, sumSq float64

	n := 0.0

	for y := range samples {
		for x := range samples {
			r, g, bl, _ := img.At(b.Min.X+(2*x+1)*b.Dx()/(2*samples), b.Min.Y+(2*y+1)*b.Dy()/(2*samples)).RGBA()
			l := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)) / 257
			sum += l
			sumSq += l * l
			n++
		}
	}

	mean := sum / n

	return math.Sqrt(math.Max(sumSq/n-mean*mean, 0)) < flatSpread
}

// GameCatalog filters the cards of a catalog of games by name.
type GameCatalog struct {
	Next interface {
		Describe(ctx context.Context, names ...string) (library.Game, bool, error)
	}
	Checker *Checker
}

// Describe answers as the catalog it wraps, with the card filtered.
func (g GameCatalog) Describe(ctx context.Context, names ...string) (library.Game, bool, error) {
	game, found, err := g.Next.Describe(ctx, names...)
	if err != nil || !found {
		return game, found, err
	}

	return g.Checker.Filter(ctx, game), true, nil
}

// SteamCatalog filters the cards of a catalog of Steam games.
type SteamCatalog struct {
	Next interface {
		DescribeApp(ctx context.Context, appID uint32) (library.Game, bool, error)
	}
	Checker *Checker
}

// DescribeApp answers as the catalog it wraps, with the card filtered.
func (s SteamCatalog) DescribeApp(ctx context.Context, appID uint32) (library.Game, bool, error) {
	game, found, err := s.Next.DescribeApp(ctx, appID)
	if err != nil || !found {
		return game, found, err
	}

	return s.Checker.Filter(ctx, game), true, nil
}
