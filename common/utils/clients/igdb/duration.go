//nolint:staticcheck // ST1003: the package's name, as in igdb.go
package igdbClient

import (
	"context"
	"fmt"
)

// GetTimeToBeat returns IGDB's average times in seconds. A missing duration must
// never prevent a game from entering the catalog, or stand in for another play style.
func (c *Client) GetTimeToBeat(ctx context.Context, gameID int) (main, extras, complete uint32) {
	if gameID <= 0 {
		return 0, 0, 0
	}

	var rows []struct {
		Main     uint32 `json:"hastily"`
		Extras   uint32 `json:"normally"`
		Complete uint32 `json:"completely"`
	}

	body := fmt.Sprintf("fields hastily,normally,completely; where game_id = %d; limit 1;", gameID)
	if err := c.query(ctx, "game_time_to_beats", body, &rows); err != nil || len(rows) == 0 {
		return 0, 0, 0
	}

	return rows[0].Main, rows[0].Extras, rows[0].Complete
}
