package igdb

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	igdbLib "github.com/Henry-Sarabia/igdb/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// searchClient answers each name with its own results or error; its poster fails or cancels.
type searchClient struct {
	fakeClient

	results   map[string][]*igdbLib.Game
	failed    map[string]error
	posterErr error
	cancel    context.CancelFunc
}

func (s *searchClient) SearchByName(_ context.Context, name string, _ int) ([]*igdbLib.Game, error) {
	return s.results[name], s.failed[name]
}

func (s *searchClient) GetPosterURL(context.Context, *igdbLib.Game) (string, error) {
	if s.cancel != nil {
		s.cancel()
	}

	return "poster", s.posterErr
}

func describeWith(client *searchClient) *Catalog {
	return NewCatalog(slog.New(slog.DiscardHandler), client, limits)
}

// An empty name is not searched, and a failed search of one name does not lose the game another
// finds; a game IGDB has a release date of gets its year, and a poster that fails is left out.
func TestDescribe_OneNameFindsIt(t *testing.T) {
	t.Parallel()

	released := time.Date(2017, 2, 24, 0, 0, 0, 0, time.UTC).Unix()
	client := &searchClient{
		results: map[string][]*igdbLib.Game{"Hollow Knight": {{Name: "Hollow Knight", FirstReleaseDate: int(released)}}},
		failed:  map[string]error{"hk_folder": errors.New("igdb is down")},
	}
	client.posterErr = errors.New("no cover")

	game, found, err := describeWith(client).Describe(context.Background(), "", "hk_folder", "Hollow Knight")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, int32(2017), game.ReleaseDate)
	assert.Empty(t, game.Poster)
}

// Nothing found is not found; every search failed is the failure.
func TestDescribe_NothingOrFailure(t *testing.T) {
	t.Parallel()

	_, found, err := describeWith(&searchClient{}).Describe(context.Background(), "Unknown")
	require.NoError(t, err)
	assert.False(t, found)

	down := errors.New("igdb is down")
	_, _, err = describeWith(&searchClient{failed: map[string]error{"A": down}}).Describe(context.Background(), "A")
	require.ErrorIs(t, err, down)
}

// A station gone before or while its game is described stops the requests.
func TestDescribe_StopsWithTheContext(t *testing.T) {
	t.Parallel()

	results := map[string][]*igdbLib.Game{"A": {{Name: "A"}}}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := describeWith(&searchClient{results: results}).Describe(ctx, "A")
	require.ErrorIs(t, err, context.Canceled)

	ctx, cancel = context.WithCancel(context.Background())
	_, _, err = describeWith(&searchClient{results: results, cancel: cancel}).Describe(ctx, "A")
	require.ErrorIs(t, err, context.Canceled)
}

// A title of punctuation only matches nothing; of two titles a name carries with edition words,
// the longer wins whatever their order.
func TestPick_Edges(t *testing.T) {
	t.Parallel()

	_, ok := pick([]string{"!!!"}, []string{"!!!"})
	assert.False(t, ok)

	i, ok := pick([]string{"Dark Souls Remastered Edition"}, []string{"Dark Souls Remastered", "Dark Souls"})
	assert.True(t, ok)
	assert.Equal(t, 0, i)
}
