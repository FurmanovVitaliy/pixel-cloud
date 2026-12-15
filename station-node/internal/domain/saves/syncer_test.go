package saves

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// memHub keeps copies in memory; gate, when set, holds every Put until it is closed.
type memHub struct {
	mu       sync.Mutex
	copies   map[string][]byte
	archives map[string]uint64
	version  int64
	puts     int
	gets     int
	gate     chan struct{}
	fail     error
	getFail  error
}

func newMemHub() *memHub {
	return &memHub{copies: map[string][]byte{}, archives: map[string]uint64{}}
}

func (h *memHub) Put(_ context.Context, user string, archive uint64, r io.Reader) (int64, error) {
	if h.gate != nil {
		<-h.gate
	}

	if h.fail != nil {
		_, _ = io.Copy(io.Discard, r)
		return 0, h.fail
	}

	data, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.version++
	h.copies[user] = data
	h.archives[user] = archive
	h.puts++

	return h.version, nil
}

func (h *memHub) Get(_ context.Context, user string, have int64, w io.Writer) (int64, uint64, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.gets++

	if h.getFail != nil {
		return 0, 0, false, h.getFail
	}

	data, ok := h.copies[user]
	if !ok || h.version <= have {
		return h.version, 0, true, nil
	}

	_, err := io.Copy(w, bytes.NewReader(data))

	return h.version, h.archives[user], false, err
}

func (h *memHub) copyOf(user string) ([]byte, uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.copies[user], h.archives[user]
}

// keyOf is the data key of archive version v in these tests.
func keyOf(v uint64) []byte {
	return bytes.Repeat([]byte{byte(v)}, trust.DataKeySize)
}

// keysFor are a session's keys that open archive version old (0: a plain copy or none) and seal
// version next.
func keysFor(old, next uint64) Keys {
	k := Keys{OldVersion: old, New: keyOf(next), NewVersion: next}
	if old > 0 {
		k.Old = keyOf(old)
	}

	return k
}

// session starts a session of the player on s with the keys, as the station does.
func session(t *testing.T, s *Syncer, keys Keys) {
	t.Helper()
	s.Hold("user_1")
	require.NoError(t, s.Restore(context.Background(), "user_1", keys))
}

func (h *memHub) putCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.puts
}

// A player's progress made on one station is there on another.
func TestSyncer_ProgressFollowsThePlayer(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	home, away := t.TempDir(), t.TempDir()
	write(t, filepath.Join(home, "user_1", "prefixes", "game", "pfx", "drive_c", "save"), "level 5")

	atHome := NewSyncer(slog.New(slog.DiscardHandler), hub, home, time.Minute)
	session(t, atHome, keysFor(0, 1))
	atHome.Upload("user_1", true)
	atHome.Close(time.Second)

	// The hub keeps only what the player's key opens.
	sealed, archive := hub.copyOf("user_1")
	assert.Equal(t, uint64(1), archive)
	assert.Equal(t, "PCA1", string(sealed[:4]))
	assert.NotContains(t, string(sealed), "level 5")

	atAway := NewSyncer(slog.New(slog.DiscardHandler), hub, away, time.Minute)
	session(t, atAway, keysFor(1, 2))
	assert.Equal(t, "level 5", read(t, filepath.Join(away, "user_1", "prefixes", "game", "pfx", "drive_c", "save")))

	// Already up to date: nothing is unpacked again, local changes stay.
	write(t, filepath.Join(away, "user_1", "prefixes", "game", "pfx", "drive_c", "save"), "level 6")
	require.NoError(t, atAway.Restore(context.Background(), "user_1", keysFor(1, 3)))
	assert.Equal(t, "level 6", read(t, filepath.Join(away, "user_1", "prefixes", "game", "pfx", "drive_c", "save")))
}

// Requests that come while an upload runs become one next upload; a restore waits for them.
func TestSyncer_CoalescesUploadsAndRestoreWaits(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	hub.gate = make(chan struct{})
	dir := t.TempDir()
	write(t, filepath.Join(dir, "user_1", "data"), "x")
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)
	session(t, s, keysFor(0, 1))

	s.Upload("user_1", false)
	s.Upload("user_1", false)
	s.Upload("user_1", true)

	restored := make(chan error, 1)
	go func() { restored <- s.Restore(context.Background(), "user_1", keysFor(1, 2)) }()

	select {
	case <-restored:
		t.Fatal("Restore did not wait for the uploads")
	case <-time.After(50 * time.Millisecond):
	}

	close(hub.gate)
	require.NoError(t, <-restored)
	s.Close(time.Second)
	assert.Equal(t, 2, hub.putCount())
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// The station keeps a player's directory while their session lasts, and not a moment after
// the hub has the final copy.
func TestSyncer_DirectoryGoesAfterTheFinalUpload(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "user_1", "data"), "level 5")
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)

	session(t, s, keysFor(0, 1))
	s.Upload("user_1", false) // a pause
	assert.Eventually(t, func() bool { return hub.putCount() == 1 }, time.Second, 5*time.Millisecond)
	assert.True(t, exists(filepath.Join(dir, "user_1", "data")), "kept while the session lasts")

	s.Upload("user_1", true)
	assert.Eventually(t, func() bool { return !exists(filepath.Join(dir, "user_1")) }, time.Second, 5*time.Millisecond)
	s.Close(time.Second)
	assert.Equal(t, 2, hub.putCount())

	left, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, left, "nothing of the player stays")
}

// A copy the hub did not take stays on the station: it is the player's only one.
func TestSyncer_DirectoryStaysWhenTheUploadFails(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	hub.fail = errors.New("the hub is away")
	dir := t.TempDir()
	write(t, filepath.Join(dir, "user_1", "data"), "level 5")
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)

	session(t, s, keysFor(0, 1))
	s.Upload("user_1", true)
	s.Close(time.Second)
	assert.Equal(t, "level 5", read(t, filepath.Join(dir, "user_1", "data")))
}

// A session that starts while the last one's final upload runs keeps the directory.
func TestSyncer_NewSessionKeepsTheDirectory(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	hub.gate = make(chan struct{})
	dir := t.TempDir()
	write(t, filepath.Join(dir, "user_1", "data"), "level 5")
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)

	session(t, s, keysFor(0, 1))
	s.Upload("user_1", true)
	s.Hold("user_1") // the player plays again here
	close(hub.gate)
	s.Close(time.Second)
	assert.Equal(t, "level 5", read(t, filepath.Join(dir, "user_1", "data")))
}

// A directory a stop left half deleted goes when the station starts again.
func TestSyncer_LeftoversGoAtStart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".user_1"+goneMarker+"1/data"), "x")
	write(t, filepath.Join(dir, "user_2", "data"), "y")
	NewSyncer(slog.New(slog.DiscardHandler), newMemHub(), dir, time.Minute)
	assert.False(t, exists(filepath.Join(dir, ".user_1"+goneMarker+"1")))
	assert.True(t, exists(filepath.Join(dir, "user_2", "data")))
}

// A plain copy from before the player's key opens once, and what goes back is sealed: the
// migration.
func TestSyncer_PlainCopyMigrates(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	from := t.TempDir()
	write(t, filepath.Join(from, "save"), "level 5")

	var plain bytes.Buffer
	require.NoError(t, Pack(from, &plain))

	hub.copies["user_1"], hub.version = plain.Bytes(), 1

	dir := t.TempDir()
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)
	session(t, s, keysFor(0, 1))
	assert.Equal(t, "level 5", read(t, filepath.Join(dir, "user_1", "save")))

	s.Upload("user_1", true)
	s.Close(time.Second)

	sealed, archive := hub.copyOf("user_1")
	assert.Equal(t, uint64(1), archive)
	assert.Equal(t, "PCA1", string(sealed[:4]))
}

// The station opens only the copy the player's browser gave the key of: another copy, an older
// one or one the key does not open is refused, and nothing of it is unpacked.
func TestSyncer_RestoreRefusesAnotherCopy(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	home := t.TempDir()
	write(t, filepath.Join(home, "user_1", "save"), "level 5")

	atHome := NewSyncer(slog.New(slog.DiscardHandler), hub, home, time.Minute)
	session(t, atHome, keysFor(0, 3))
	atHome.Upload("user_1", true)
	atHome.Close(time.Second)

	for name, keys := range map[string]Keys{
		"a plain copy expected": keysFor(0, 4),
		"an older version":      keysFor(2, 4),
		"another key":           {Old: keyOf(9), OldVersion: 3, New: keyOf(4), NewVersion: 4},
	} {
		away := t.TempDir()
		s := NewSyncer(slog.New(slog.DiscardHandler), hub, away, time.Minute)
		s.Hold("user_1")
		require.Error(t, s.Restore(context.Background(), "user_1", keys), name)
		assert.False(t, exists(filepath.Join(away, "user_1", "save")), name)
		s.Close(time.Second)
	}
}

// Without the player's keys nothing goes to the hub: a session whose data was never opened (a
// clean profile, a failed start) has nothing the player could open.
func TestSyncer_NoKeysNoUpload(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "user_1", "data"), "level 5")
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)

	s.Hold("user_1")
	s.Upload("user_1", false)
	s.Upload("user_1", true)
	s.Close(time.Second)

	assert.Equal(t, 0, hub.putCount())
	assert.Equal(t, "level 5", read(t, filepath.Join(dir, "user_1", "data")))
}

// The keys are wiped once the player's last session here has ended and its copy is sent.
func TestSyncer_KeysWipedAfterTheSession(t *testing.T) {
	t.Parallel()

	hub := newMemHub()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "user_1", "data"), "level 5")
	s := NewSyncer(slog.New(slog.DiscardHandler), hub, dir, time.Minute)

	keys := keysFor(0, 1)
	newKey := keys.New
	session(t, s, keys)
	s.Upload("user_1", true)
	assert.Eventually(t, func() bool { return hub.putCount() == 1 }, time.Second, 5*time.Millisecond)
	assert.Eventually(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()

		return s.users["user_1"].keys == nil
	}, time.Second, 5*time.Millisecond)
	assert.Equal(t, make([]byte, trust.DataKeySize), newKey)
	s.Close(time.Second)
}
