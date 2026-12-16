// Package touchlayouts keeps each player's touch gamepad layouts on the hub's disk, beside their
// saves and in the same backup: the browser draws its on-screen gamepad from them on any device
// the player logs in on. The hub reads nothing in a layout; it keeps a JSON object of a bounded
// size, as the player's browser gave it.
package touchlayouts

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
)

// MaxBytes bounds a player's layouts: three layouts of a dozen controls are a few KiB.
const MaxBytes = 32 << 10

// Dir is the store's directory inside the saves directory; deleting a player's saves deletes
// their layouts too (saves.Store.Delete).
const Dir = saves.TouchLayoutsDir

var (
	// ErrBadUser means the user is not a player directory name, user_<id>.
	ErrBadUser = errors.New("touchlayouts: invalid user")
	// ErrBadLayouts means the layouts are not a JSON object or exceed MaxBytes.
	ErrBadLayouts = errors.New("touchlayouts: not a JSON object of the allowed size")
	// ErrDeleted means the player's account is deleted; their data is not kept again.
	ErrDeleted = errors.New("touchlayouts: the player is deleted")
)

var userPattern = regexp.MustCompile(`^user_\d+$`)

// Store keeps the layouts in <saves>/touch-layouts as user_<id>.json, each written by a single
// rename, so a file on disk is always whole.
type Store struct {
	dir   string
	saves string
	mu    sync.Mutex
}

// NewStore creates the store's directory inside savesDir if needed.
func NewStore(savesDir string) (*Store, error) {
	dir := filepath.Join(savesDir, Dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}

	return &Store{dir: dir, saves: savesDir}, nil
}

func (s *Store) path(user string) string { return filepath.Join(s.dir, user+".json") }

// deleted: the saves store's mark of a deleted account holds for the layouts too.
func (s *Store) deleted(user string) bool {
	_, err := os.Stat(filepath.Join(s.saves, saves.DeletedMark(user)))
	return err == nil
}

// Get gives the user's layouts; nil when they kept none.
func (s *Store) Get(user string) ([]byte, error) {
	if !userPattern.MatchString(user) {
		return nil, ErrBadUser
	}

	data, err := os.ReadFile(s.path(user))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	return data, err
}

// Put keeps the user's layouts in place of the ones before.
func (s *Store) Put(user string, data []byte) error {
	if !userPattern.MatchString(user) {
		return ErrBadUser
	}

	if len(data) > MaxBytes || !isObject(data) {
		return ErrBadLayouts
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.deleted(user) {
		return ErrDeleted
	}

	tmp, err := os.CreateTemp(s.dir, user+".*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // a no-op once renamed

	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}

	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err != nil { //coverage:ignore OS write/sync/close failure on newly created temp file
		return err
	}

	return os.Rename(tmp.Name(), s.path(user))
}

// Delete removes the user's layouts; a user without them is no error.
func (s *Store) Delete(user string) error {
	if !userPattern.MatchString(user) {
		return ErrBadUser
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.Remove(s.path(user)); err != nil && !errors.Is(err, os.ErrNotExist) { //coverage:ignore OS remove failure in writable dir
		return err
	}

	return nil
}

func isObject(data []byte) bool {
	trimmed := bytes.TrimSpace(data)

	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}
