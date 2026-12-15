package imagecheck

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hugePNG is a PNG header that claims w×h pixels: what a reader of the header alone believes.
func hugePNG(w, h uint32) []byte {
	var buf bytes.Buffer

	buf.WriteString("\x89PNG\r\n\x1a\n")

	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 2 // 8 bits, RGB

	chunk := append([]byte("IHDR"), ihdr...)
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(ihdr)))
	buf.Write(chunk)
	_ = binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(chunk))

	return buf.Bytes()
}

// A picture that cannot be read — not an address, not there, not a picture, too large in bytes
// or in pixels — is kept: the check is no reason to lose it.
func TestFilter_KeepsWhatItCannotRead(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/text":
			_, _ = w.Write([]byte("not a picture"))
		case "/big":
			_, _ = w.Write(make([]byte, maxBytes+10))
		case "/huge":
			_, _ = w.Write(hugePNG(100_000, 100_000))
		}
	}))
	defer srv.Close()

	shots := []string{"http://bad\x7f/x.png", "http://127.0.0.1:1/x.png", srv.URL + "/text", srv.URL + "/big", srv.URL + "/huge"}
	got := New(slog.New(slog.DiscardHandler)).Filter(context.Background(), library.Game{Screenshots: shots, Poster: srv.URL + "/text"})

	assert.Equal(t, shots, got.Screenshots)
	assert.Equal(t, srv.URL+"/text", got.Poster)
}

// A picture of no pixels has one color.
func TestFlat_Empty(t *testing.T) {
	t.Parallel()

	assert.True(t, flat(image.NewRGBA(image.Rect(0, 0, 0, 0))))
}

type games struct {
	game  library.Game
	found bool
	err   error
}

func (g games) Describe(context.Context, ...string) (library.Game, bool, error) {
	return g.game, g.found, g.err
}

func (g games) DescribeApp(context.Context, uint32) (library.Game, bool, error) {
	return g.game, g.found, g.err
}

// The catalogs' cards are filtered; a game not found or a failed catalog passes through as it is.
func TestCatalogs_FilterTheirCards(t *testing.T) {
	t.Parallel()

	checker := New(slog.New(slog.DiscardHandler))
	card := library.Game{Name: "A", Screenshots: []string{}}

	got, found, err := GameCatalog{Next: games{game: card, found: true}, Checker: checker}.Describe(context.Background(), "A")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, card, got)

	_, found, err = GameCatalog{Next: games{}, Checker: checker}.Describe(context.Background(), "A")
	require.NoError(t, err)
	assert.False(t, found)

	got, found, err = SteamCatalog{Next: games{game: card, found: true}, Checker: checker}.DescribeApp(context.Background(), 1)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, card, got)

	down := errors.New("down")
	_, _, err = SteamCatalog{Next: games{err: down}, Checker: checker}.DescribeApp(context.Background(), 1)
	require.ErrorIs(t, err, down)
}
