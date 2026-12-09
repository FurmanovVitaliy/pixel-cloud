package saves

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A session that never ran lets the directory go back to no session; the station has a copy of
// the player's only once it sent or fetched one.
func TestSyncer_LetAndHasCopy(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := NewSyncer(slog.New(slog.DiscardHandler), newMemHub(), dir, time.Minute)

	t.Cleanup(func() { s.Close(time.Second) })

	s.Let("user_1") // without a hold
	s.Hold("user_1")
	s.Let("user_1")
	assert.False(t, s.HasCopy("user_1"))

	session(t, s, keysFor(0, 1))
	write(t, filepath.Join(dir, "user_1", "save.dat"), "x")
	s.Upload("user_1", false)

	require.Eventually(t, func() bool { return s.HasCopy("user_1") }, 5*time.Second, 5*time.Millisecond)
}

// A closing syncer sends nothing more, and the upload of a player without a directory fails quietly.
func TestSyncer_UploadsThatDoNotGo(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, t.TempDir(), time.Minute)

	session(t, s, keysFor(0, 1))
	s.Upload("user_1", false) // no directory: nothing goes
	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()

		return !s.users["user_1"].running
	}, 5*time.Second, 5*time.Millisecond)

	s.Close(time.Second)
	s.Upload("user_1", true)
	assert.Zero(t, hub.putCount())
}

// A hub that fails, or a copy that does not open or unpack, leaves the player's directory as it was.
func TestSyncer_RestoreThatFails(t *testing.T) {
	t.Parallel()

	for name, set := range map[string]func(h *memHub){
		"the hub fails": func(h *memHub) { h.getFail = errors.New("hub down") },
		"a broken copy": func(h *memHub) { h.copies["user_1"], h.version = []byte("not a copy"), 5 },
		"a sealed copy of another key": func(h *memHub) {
			h.copies["user_1"], h.archives["user_1"], h.version = []byte("sealed?"), 3, 5
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			hub := newMemHub()
			set(hub)

			dir := t.TempDir()
			write(t, filepath.Join(dir, "user_1", "keep"), "mine")

			s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)

			t.Cleanup(func() { s.Close(time.Second) })

			keys := keysFor(0, 1)
			if name == "a sealed copy of another key" {
				keys = keysFor(3, 4)
			}

			require.Error(t, s.Restore(context.Background(), "user_1", keys))
			assert.Equal(t, "mine", read(t, filepath.Join(dir, "user_1", "keep")))
		})
	}

	s := NewSyncer(slog.New(slog.DiscardHandler), newMemHub(), filepath.Join(t.TempDir(), "none"), time.Minute)
	require.Error(t, s.Restore(context.Background(), "user_1", keysFor(0, 1)), "no players' directory")
	s.Close(time.Second)

	_ = os.Remove("")
}

// A player's directory without the session's keys is not sent: the copy could not be sealed.
func TestSyncer_NoKeysNothingSent(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	dir := t.TempDir()
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)

	t.Cleanup(func() { s.Close(time.Second) })

	s.Hold("user_1")
	write(t, filepath.Join(dir, "user_1", "save.dat"), "x")
	s.Upload("user_1", false)

	require.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()

		return !s.users["user_1"].running
	}, 5*time.Second, 5*time.Millisecond)
	assert.Zero(t, hub.putCount())
}
