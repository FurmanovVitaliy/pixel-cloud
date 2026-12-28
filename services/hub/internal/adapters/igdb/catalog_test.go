package igdb

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	igdbLib "github.com/Henry-Sarabia/igdb/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeClient answers as IGDB would for one game and counts the screenshot requests.
type fakeClient struct {
	game        *igdbLib.Game
	err         error
	screenshots int
}

func (f *fakeClient) GetOneByName(context.Context, string) (*igdbLib.Game, error) {
	return f.game, f.err
}

func (f *fakeClient) SearchByName(context.Context, string, int) ([]*igdbLib.Game, error) {
	return []*igdbLib.Game{f.game}, f.err
}

func (f *fakeClient) GetBySteamAppID(context.Context, uint32) (*igdbLib.Game, error) {
	return f.game, f.err
}

func (f *fakeClient) GetPosterURL(context.Context, *igdbLib.Game) (string, error) {
	return "poster", nil
}

func (f *fakeClient) GetVideoURLs(context.Context, *igdbLib.Game, int) ([]string, error) {
	return []string{"https://www.youtube.com/watch?v=x"}, nil
}

func (f *fakeClient) GetScreenshotURLs(context.Context, *igdbLib.Game, int) ([]string, error) {
	f.screenshots++
	return []string{"shot1"}, nil
}

func (f *fakeClient) GetArtworkURLs(context.Context, *igdbLib.Game, int) ([]string, error) {
	return []string{"art1"}, nil
}

func (f *fakeClient) GetGenres(context.Context, *igdbLib.Game) ([]string, error) {
	return []string{"Platform"}, nil
}

func (f *fakeClient) GetDevAndPub(context.Context, *igdbLib.Game) (string, string, error) {
	return "Team Cherry", "Team Cherry", nil
}

func (f *fakeClient) GetRatingPEGI(context.Context, *igdbLib.Game) (string, error) {
	return "7", nil
}

func (f *fakeClient) GetTimeToBeat(context.Context, int) (uint32, uint32, uint32) {
	return 3600, 7200, 10800
}

var limits = Limits{Screenshots: 5, Artworks: 5, Videos: 5}

// Steam has the screenshots; IGDB adds its artworks, not its screenshots.
func TestDescribeSteamAppTakesTheGame(t *testing.T) {
	t.Parallel()

	client := &fakeClient{game: &igdbLib.Game{Name: "Hollow Knight", TotalRating: 91.5}}

	game, found, err := NewCatalog(slog.New(slog.DiscardHandler), client, limits).DescribeSteamApp(context.Background(), 367520)

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "Hollow Knight", game.Name)
	assert.InDelta(t, float32(91.5), game.Rating, 1e-4)
	assert.Equal(t, []string{"https://www.youtube.com/watch?v=x"}, game.Trailers)
	assert.Equal(t, []string{"art1"}, game.Screenshots)
	assert.Equal(t, "7", game.AgeRating)
	assert.Equal(t, uint32(7200), game.TimeToBeat.Extras)
	assert.Zero(t, client.screenshots, "IGDB's screenshots are not asked for")
}

// The circle mode's games have no store behind them: IGDB's screenshots come before its artworks.
func TestDescribeTakesScreenshotsAndArtworks(t *testing.T) {
	t.Parallel()

	client := &fakeClient{game: &igdbLib.Game{Name: "Hollow Knight"}}

	game, found, err := NewCatalog(slog.New(slog.DiscardHandler), client, limits).Describe(context.Background(), "Hollow Knight")

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, []string{"shot1", "art1"}, game.Screenshots)
	assert.Equal(t, 1, client.screenshots)
}

func TestDescribeSteamAppNotFound(t *testing.T) {
	t.Parallel()

	_, found, err := NewCatalog(slog.New(slog.DiscardHandler), &fakeClient{}, limits).DescribeSteamApp(context.Background(), 1493710)

	require.NoError(t, err)
	assert.False(t, found)
}

func TestDescribeSteamAppError(t *testing.T) {
	t.Parallel()

	_, found, err := NewCatalog(slog.New(slog.DiscardHandler), &fakeClient{err: errors.New("igdb down")}, limits).DescribeSteamApp(context.Background(), 367520)

	require.Error(t, err)
	assert.False(t, found)
}
