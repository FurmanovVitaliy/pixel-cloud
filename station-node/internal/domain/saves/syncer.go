package saves

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
)

// Hub is where the copies of players' data live.
type Hub interface {
	// Put sends the copy read from r, sealed as archiveVersion, and returns the
	// version the hub gave it.
	Put(ctx context.Context, user string, archiveVersion uint64, r io.Reader) (int64, error)
	// Get writes the hub's copy to w if it is newer than have and returns its version and the
	// archive version it is sealed as, 0 for a plain copy; upToDate means nothing was written.
	Get(ctx context.Context, user string, have int64, w io.Writer) (version int64, archiveVersion uint64, upToDate bool, err error)
}

// Keys are what the player's browser gives the station for a session: the data key
// and archive version of the player's copy in the hub, none when that copy is plain or there is
// none, and the data key and archive version the session's uploads are sealed with.
type Keys struct {
	Old        []byte
	OldVersion uint64
	New        []byte
	NewVersion uint64
}

// Wipe clears the keys; nil has nothing to clear.
func (k *Keys) Wipe() {
	if k != nil {
		clear(k.Old)
		clear(k.New)
	}
}

// ErrOtherCopy means the hub sent another copy than the one whose key the player's browser gave.
var ErrOtherCopy = errors.New("the hub's copy of the player is not the one the player's browser opened")

// Syncer keeps the players' directories under usersDir in step with the hub.
type Syncer struct {
	log      *slog.Logger
	hub      Hub
	usersDir string
	// uploadTimeout bounds one upload; a copy is several hundred megabytes.
	uploadTimeout time.Duration

	ctx    context.Context //nolint:containedctx // the syncer's lifetime context, canceled by Stop
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	idle    *sync.Cond
	users   map[string]*uploads
	closing bool
}

// uploads is the upload state of one player: one runs at a time, and requests that come
// meanwhile become a single next one.
type uploads struct {
	running bool
	pending bool
	// sessions is how many of the player's sessions on this station use their directory.
	sessions int
	// ended: the player's last session here has ended; once its final upload is sent, the
	// directory goes.
	ended bool
	// keys are the keys of the player's session here; nil: nothing is uploaded, for nothing
	// could open it. They are wiped once no session of the player's is left here
	// and nothing is being sent.
	keys *Keys
}

// dropKeys wipes the player's keys when nothing here needs them any more; s.mu is held.
func dropKeys(st *uploads) {
	if st.sessions == 0 && !st.running && st.keys != nil {
		st.keys.Wipe()
		st.keys = nil
	}
}

// goneMarker names a removed player's directory until it is deleted.
const goneMarker = ".gone-"

// NewSyncer creates a syncer.
func NewSyncer(log *slog.Logger, hub Hub, usersDir string, uploadTimeout time.Duration) *Syncer {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Syncer{log: log.With(slog.String("component", "saves")), hub: hub, usersDir: usersDir, uploadTimeout: uploadTimeout, ctx: ctx, cancel: cancel, users: map[string]*uploads{}}
	s.idle = sync.NewCond(&s.mu)
	// What a stop left half deleted.
	if gone, err := filepath.Glob(filepath.Join(usersDir, ".*"+goneMarker+"*")); err == nil {
		for _, dir := range gone {
			_ = os.RemoveAll(dir)
		}
	}

	return s
}

// state is the player's upload state; s.mu is held.
func (s *Syncer) state(user string) *uploads {
	st := s.users[user]
	if st == nil {
		st = &uploads{}
		s.users[user] = st
	}

	return st
}

// Hold keeps the player's directory on this station while a session of theirs uses it.
// A session that ends lets it go with its final Upload; one that never started, with Let.
func (s *Syncer) Hold(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	st := s.state(user)
	st.sessions++
	st.ended = false
}

// Let releases the hold of a session that never ran; the directory stays.
func (s *Syncer) Let(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	st := s.state(user)
	if st.sessions > 0 {
		st.sessions--
	}

	dropKeys(st)
}

// HasCopy reports whether this station keeps a copy of the player's data it had from or
// sent to the hub.
func (s *Syncer) HasCopy(user string) bool {
	return readVersion(filepath.Join(s.usersDir, user)) > 0
}

// Restore brings the player's directory to the hub's copy if the hub has a newer one, opened
// with the old key of keys; the hub's copy must be the one the keys name. It waits for the
// player's uploads first, so it never fetches what this station is still sending. The keys stay
// for the session's uploads, even when the restore fails: the caller hands them over.
func (s *Syncer) Restore(ctx context.Context, user string, keys Keys) error {
	s.mu.Lock()
	for st := s.users[user]; st != nil && st.running; st = s.users[user] {
		s.idle.Wait()
	}

	st := s.state(user)
	st.keys.Wipe()
	st.keys = &keys
	s.mu.Unlock()

	dir := filepath.Join(s.usersDir, user)
	have := readVersion(dir)

	tmp, err := os.CreateTemp(s.usersDir, "."+user+".download-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	defer func() { _ = tmp.Close() }()

	version, archive, upToDate, err := s.hub.Get(ctx, user, have, tmp)
	if err != nil || upToDate {
		return err
	}

	if archive != keys.OldVersion {
		return ErrOtherCopy
	}

	if _, seekErr := tmp.Seek(0, io.SeekStart); seekErr != nil { //coverage:ignore the disk failing under the station
		return seekErr
	}

	plain := tmp
	if archive > 0 {
		opened, openErr := s.open(user, tmp, keys.Old, archive)
		if openErr != nil {
			return openErr
		}

		defer func() { _ = os.Remove(opened.Name()) }()
		defer func() { _ = opened.Close() }()

		plain = opened
	}

	if err := Unpack(plain, dir); err != nil {
		return fmt.Errorf("%s: %w", describeCopy(plain), err)
	}

	return writeVersion(dir, version)
}

// describeCopy names the copy a restore could not unpack by its size and sha256: two failed
// restores of one version tell a copy that differs from one read differently.
func describeCopy(f *os.File) string {
	info, err := f.Stat()
	if err != nil { //coverage:ignore the disk failing under the station
		return "the copy"
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil { //coverage:ignore the disk failing under the station
		return fmt.Sprintf("the copy of %d bytes", info.Size())
	}

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil { //coverage:ignore the disk failing under the station
		return fmt.Sprintf("the copy of %d bytes", info.Size())
	}

	return fmt.Sprintf("the copy of %d bytes, sha256 %x", info.Size(), h.Sum(nil))
}

// open opens the sealed copy into a file of its own in usersDir, a tmpfs on an installed
// station: nothing is unpacked before the whole copy proves the player's. The sealed copy goes
// once opened: beside the opened copy and the unpacked one it would take a third share of the
// tmpfs, and a player's copy of near a gigabyte no longer fitted.
func (s *Syncer) open(user string, sealed *os.File, key []byte, archive uint64) (*os.File, error) {
	f, err := os.CreateTemp(s.usersDir, "."+user+".open-")
	if err != nil { //coverage:ignore the disk failing under the station
		return nil, err
	}

	err = trust.OpenArchive(f, sealed, key, trust.ArchiveVersion{Player: user, Version: archive})
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}

	if err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())

		return nil, err
	}

	_ = sealed.Close()
	_ = os.Remove(sealed.Name())

	return f, nil
}

// Upload sends the player's directory to the hub in the background (when a session
// pauses and when it ends). final ends the session's hold: once no session of the player's
// is left here and the copy is sent, the directory goes.
func (s *Syncer) Upload(user string, final bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closing {
		return
	}

	st := s.state(user)
	if final {
		if st.sessions > 0 {
			st.sessions--
		}

		st.ended = st.sessions == 0
	}
	// Nothing opened the player's data in this session: there is nothing to send.
	if st.keys == nil {
		return
	}

	if st.running {
		st.pending = true
		return
	}

	st.running = true

	s.wg.Add(1)
	go s.run(user, final)
}

func (s *Syncer) run(user string, final bool) {
	defer s.wg.Done()

	log := s.log.With(slog.String("op", "saves.Syncer.upload"), slog.String("user", user))
	for {
		err := s.upload(user)
		if err != nil {
			log.Error("failed to send the player's data to the hub", slog.Any("error", err), slog.Bool("final", final))
		} else {
			log.Info("player's data sent to the hub", slog.Bool("final", final))
		}

		s.mu.Lock()

		st := s.users[user]
		if st.pending && !s.closing {
			st.pending = false
			s.mu.Unlock()

			continue
		}
		// The hub has the copy and no session here uses it: the station keeps nothing of the
		// player. A copy the hub did not take stays for the next try.
		var gone string
		if err == nil && st.ended && st.sessions == 0 {
			gone = s.takeAway(user)
			st.ended = false
		}

		st.running, st.pending = false, false
		dropKeys(st)

		s.idle.Broadcast()
		s.mu.Unlock()

		if gone != "" {
			if err := os.RemoveAll(gone); err != nil { //coverage:ignore the disk failing under the station
				log.Error("failed to delete the player's directory", slog.Any("error", err))
			}
		}

		return
	}
}

// takeAway moves the player's directory out of the way at once, under s.mu, so that a
// session starting next makes a new one; the caller deletes what it returns.
func (s *Syncer) takeAway(user string) string {
	gone := filepath.Join(s.usersDir, "."+user+goneMarker+strconv.FormatInt(time.Now().UnixNano(), 10))
	if err := os.Rename(filepath.Join(s.usersDir, user), gone); err != nil { //coverage:ignore the disk failing under the station
		return ""
	}

	return gone
}

func (s *Syncer) upload(user string) error {
	dir := filepath.Join(s.usersDir, user)
	if _, err := os.Stat(dir); err != nil {
		return err
	}

	// Restore replaces the keys and dropKeys wipes them only while nothing is being sent.
	s.mu.Lock()
	keys := s.users[user].keys
	s.mu.Unlock()

	if keys == nil { //coverage:ignore Upload sends only with keys, and dropKeys waits for the send
		return errors.New("the player's data has no keys here")
	}

	ctx, cancel := context.WithTimeout(s.ctx, s.uploadTimeout)
	defer cancel()

	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(seal(dir, user, keys, pw)) }()

	version, err := s.hub.Put(ctx, user, keys.NewVersion, pr)
	_ = pr.CloseWithError(errors.New("upload ended"))

	if err != nil {
		return err
	}

	return writeVersion(dir, version)
}

// Close takes no more uploads, lets the running ones finish for up to wait, then cancels
// them.
func (s *Syncer) Close(wait time.Duration) {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()

	done := make(chan struct{})

	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(wait):
	}

	s.cancel()
	<-done

	s.mu.Lock()
	for _, st := range s.users {
		st.keys.Wipe()
		st.keys = nil
	}
	s.mu.Unlock()
}

// seal writes the player's directory into w sealed with the session's new data key.
func seal(dir, user string, keys *Keys, w io.Writer) error {
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(Pack(dir, pw)) }()

	err := trust.SealArchive(w, pr, keys.New, trust.ArchiveVersion{Player: user, Version: keys.NewVersion})
	_ = pr.CloseWithError(errors.New("sealing ended"))

	return err
}

func readVersion(dir string) int64 {
	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	raw, err := os.ReadFile(filepath.Join(dir, versionFile))
	if err != nil {
		return 0
	}

	v, _ := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)

	return v
}

// writeVersion replaces the marker through a temporary file: a rename replaces whatever has
// the marker's name, a link included, instead of writing through it.
func writeVersion(dir string, version int64) error {
	tmp, err := os.CreateTemp(dir, versionFile+".*")
	if err != nil { //coverage:ignore the disk failing under the station
		return err
	}

	_, err = tmp.WriteString(strconv.FormatInt(version, 10))
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(dir, versionFile))
	}

	if err != nil { //coverage:ignore the disk failing under the station
		_ = os.Remove(tmp.Name())
	}

	return err
}
