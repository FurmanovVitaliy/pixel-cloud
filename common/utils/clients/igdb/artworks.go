//nolint:staticcheck // ST1003: the package's name, as in igdb.go
package igdbClient

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Henry-Sarabia/igdb/v2"
)

// GetArtworkURLs returns up to limit artwork URLs of the game with no logo or other words drawn on
// them, as IGDB's image types tell it. Artworks known to be clean come first, in IGDB's order; the ones
// IGDB has not typed may carry a logo and only follow them.
func (c *Client) GetArtworkURLs(ctx context.Context, game *igdb.Game, limit int) ([]string, error) {
	if len(game.Artworks) == 0 || limit <= 0 {
		return []string{}, nil
	}

	ids := make([]string, len(game.Artworks))
	for i, id := range game.Artworks {
		ids[i] = strconv.Itoa(id)
	}

	var rows []struct {
		ID   int    `json:"id"`
		URL  string `json:"url"`
		Type struct {
			Name string `json:"name"`
		} `json:"image_type"`
	}

	body := fmt.Sprintf("fields url,image_type.name; where id = (%s); limit %d;", strings.Join(ids, ","), len(ids))
	if err := c.query(ctx, "artworks", body, &rows); err != nil {
		return nil, err
	}

	// IGDB answers in the order of its own ids, not in the order the game lists them.
	clean, untyped := map[int]string{}, map[int]string{}

	for _, row := range rows {
		switch {
		case row.URL == "" || hasWords(row.Type.Name):
		case row.Type.Name == "":
			untyped[row.ID] = row.URL
		default:
			clean[row.ID] = row.URL
		}
	}

	urls := make([]string, 0, len(rows))

	for _, kind := range []map[int]string{clean, untyped} {
		for _, id := range game.Artworks {
			if url, ok := kind[id]; ok {
				urls = append(urls, url)
			}
		}
	}

	return urls[:min(limit, len(urls))], nil
}

// hasWords tells by the name of an image type whether such pictures have words on them: a logo, a key
// art with one, an infographic. The names are IGDB's and the API does not list them in its reference.
func hasWords(imageType string) bool {
	name := strings.ToLower(imageType)

	return strings.Contains(name, "infographic") ||
		(strings.Contains(name, "logo") && !strings.Contains(name, "without") && !strings.Contains(name, "no logo"))
}
