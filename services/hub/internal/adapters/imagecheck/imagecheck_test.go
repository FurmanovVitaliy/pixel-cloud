package imagecheck

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
)

func picture(w, h int, fill func(x, y int) color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, fill(x, y))
		}
	}

	return img
}

func TestFilterLeavesOutSmallAndOneColorShots(t *testing.T) {
	t.Parallel()

	stripes := func(x, _ int) color.Color { return color.Gray{Y: uint8(x * 255 / 1280)} }
	white := func(_, _ int) color.Color { return color.White }
	pictures := map[string]image.Image{
		"/good.png":  picture(1280, 720, stripes),
		"/white.png": picture(1280, 720, white),
		"/small.png": picture(640, 360, stripes),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		img, ok := pictures[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}

		_ = png.Encode(w, img)
	}))
	defer srv.Close()

	game := library.Game{
		Name:        "test",
		Poster:      srv.URL + "/white.png",
		Screenshots: []string{srv.URL + "/good.png", srv.URL + "/white.png", srv.URL + "/small.png", srv.URL + "/missing.png"},
	}
	got := New(slog.New(slog.DiscardHandler)).Filter(context.Background(), game)

	want := []string{srv.URL + "/good.png", srv.URL + "/missing.png"}
	if len(got.Screenshots) != len(want) || got.Screenshots[0] != want[0] || got.Screenshots[1] != want[1] {
		t.Fatalf("screenshots = %v, want %v (a shot that cannot be fetched is kept)", got.Screenshots, want)
	}

	if got.Poster != "" {
		t.Fatalf("poster of one color kept: %q", got.Poster)
	}
}

func TestSourcesOfAnIGDBURL(t *testing.T) {
	t.Parallel()

	full, small := sources("//images.igdb.com/igdb/image/upload/t_thumb/abc.jpg")
	if full != "https://images.igdb.com/igdb/image/upload/t_original/abc.jpg" ||
		small != "https://images.igdb.com/igdb/image/upload/t_screenshot_med/abc.jpg" {
		t.Fatalf("sources = %q, %q", full, small)
	}
}
