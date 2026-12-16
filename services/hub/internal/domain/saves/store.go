// Package saves keeps the copies of each player's data on the hub's disk: stations
// send one when a session pauses or ends and fetch the newest before a session starts. The
// last few stay, so a broken or forged upload can be undone.
package saves

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// ErrBadUser means the user is not a player directory name, user_<id>.
	ErrBadUser = errors.New("saves: invalid user")
	// ErrNoSaves means the hub has no copy for the user.
	ErrNoSaves = errors.New("saves: no copy")
	// ErrTooLarge means the copy exceeds the size limit.
	ErrTooLarge = errors.New("saves: copy too large")
	// ErrDeleted means the player's account is deleted; their data is not kept again.
	ErrDeleted = errors.New("saves: the player is deleted")
)

// DeletedMark is the file, user_<id>.deleted, that marks in the store's directory a player
// whose account was deleted. auth's invite -delete leaves it, as it cannot reach the hub's
// memory to stop the uploads a session's end allows.
func DeletedMark(user string) string { return user + ".deleted" }

var userPattern = regexp.MustCompile(`^user_\d+$`)

// TouchLayoutsDir is the directory in the store's own where package touchlayouts keeps each
// player's touch gamepad layouts, user_<id>.json: they go with the player's copies, in the same
// backup, and Delete removes them too.
const TouchLayoutsDir = "touch-layouts"

// Store keeps the copies in dir as user_<id>.<version>.tar.gz, each written by a single
// rename, so a copy on disk is always whole. A copy sealed under the player's key
// has its keys beside it, user_<id>.<version>.keys.json, written before the copy is renamed
// into place: a whole copy always has its keys.
type Store struct {
	dir      string
	maxBytes int64
	// keep is how many copies of a player stay, the newest included.
	keep int

	mu    sync.Mutex
	users map[string]*sync.Mutex
}

// NewStore creates dir if needed.
func NewStore(dir string, maxBytes int64) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}

	return &Store{dir: dir, maxBytes: maxBytes, keep: 1, users: map[string]*sync.Mutex{}}, nil
}

// KeepVersions makes the store keep the last n copies of each player; fewer than one is one.
func (s *Store) KeepVersions(n int) *Store {
	s.keep = max(n, 1)
	return s
}

// Version is a stored copy of a player's data.
type Version struct {
	Version int64
	Size    int64
}

func (s *Store) lock(user string) func() {
	s.mu.Lock()

	m, ok := s.users[user]
	if !ok {
		m = &sync.Mutex{}
		s.users[user] = m
	}
	s.mu.Unlock()
	m.Lock()

	return m.Unlock
}

// ArchiveKeys are what opens a sealed copy: the version sealed into it and its data key wrapped
// under each of the player's devices, by device id.
type ArchiveKeys struct {
	ArchiveVersion uint64            `json:"archive_version"`
	Wraps          map[string][]byte `json:"wraps"`
}

// Put stores the copy read from r and returns its version, newer than any before.
func (s *Store) Put(user string, r io.Reader) (int64, error) {
	return s.PutSealed(user, r, nil)
}

// PutSealed stores a copy sealed under keys like Put; nil keys store a plain copy. The copy
// comes into a file of its own without the user's lock, which only its rename into place takes:
// a station sends it for minutes, and the player's copy is read meanwhile.
func (s *Store) PutSealed(user string, r io.Reader, keys *ArchiveKeys) (int64, error) {
	if !userPattern.MatchString(user) {
		return 0, ErrBadUser
	}

	tmp, err := os.CreateTemp(s.dir, user+".*.tmp")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // a no-op once renamed

	n, err := io.Copy(tmp, io.LimitReader(r, s.maxBytes+1))
	if err == nil && n > s.maxBytes {
		err = ErrTooLarge
	}

	if err == nil {
		err = tmp.Sync()
	}

	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return 0, err
	}

	defer s.lock(user)()

	return s.store(user, tmp.Name(), keys)
}

// store makes the file at tmp the user's newest copy, with its keys if sealed, and drops the
// copies past keep; the user's lock is held.
func (s *Store) store(user, tmp string, keys *ArchiveKeys) (int64, error) {
	if s.deleted(user) {
		return 0, ErrDeleted
	}

	old, _ := s.versions(user)

	version := time.Now().UnixNano()
	if len(old) > 0 && version <= old[len(old)-1] {
		version = old[len(old)-1] + 1
	}

	if keys != nil {
		if err := s.writeKeys(user, version, keys); err != nil {
			return 0, err
		}
	}

	if err := os.Rename(tmp, s.path(user, version)); err != nil { //coverage:ignore same-directory atomic rename after CreateTemp
		_ = os.Remove(s.keysPath(user, version))
		return 0, err
	}

	if drop := len(old) + 1 - s.keep; drop > 0 {
		for _, v := range old[:drop] {
			_ = os.Remove(s.path(user, v))
			_ = os.Remove(s.keysPath(user, v))
		}
	}
	// A sealed copy leaves no plain one of the player behind:
	// the copies from before the player's key go with the first copy under it.
	if keys != nil {
		for _, v := range old {
			if _, err := os.Stat(s.keysPath(user, v)); errors.Is(err, os.ErrNotExist) {
				_ = os.Remove(s.path(user, v))
			}
		}
	}
	// The mark may have come while the copy was renamed, after invite removed the copies it
	// found: the copy goes again. invite writes the mark before it removes them.
	if s.deleted(user) { //coverage:ignore race window between two deleted() checks under user lock
		_ = os.Remove(s.path(user, version))
		_ = os.Remove(s.keysPath(user, version))

		return 0, ErrDeleted
	}

	return version, nil
}

// writeKeys puts the keys of a copy in place by a rename.
func (s *Store) writeKeys(user string, version int64, keys *ArchiveKeys) error {
	data, err := json.Marshal(keys)
	if err != nil { //coverage:ignore ArchiveKeys is plain JSON fields
		return err
	}

	tmp, err := os.CreateTemp(s.dir, user+".*.keys.tmp")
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

	return os.Rename(tmp.Name(), s.keysPath(user, version))
}

// readKeys reads the keys of a copy; nil for a plain one.
func (s *Store) readKeys(user string, version int64) (*ArchiveKeys, error) {
	data, err := os.ReadFile(s.keysPath(user, version))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil //nolint:nilnil // a plain copy has no keys
	}

	if err != nil {
		return nil, err
	}

	var keys ArchiveKeys
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, err
	}

	return &keys, nil
}

// Keys gives the newest copy's version and keys; nil keys for a plain copy, ErrNoSaves when
// there is no copy.
func (s *Store) Keys(user string) (int64, *ArchiveKeys, error) {
	if !userPattern.MatchString(user) {
		return 0, nil, ErrBadUser
	}
	defer s.lock(user)()

	versions, err := s.versions(user)
	if err != nil {
		return 0, nil, err
	}

	if len(versions) == 0 {
		return 0, nil, ErrNoSaves
	}

	version := versions[len(versions)-1]
	keys, err := s.readKeys(user, version)

	return version, keys, err
}

// AddWrap gives the newest sealed copy the data key wrapped under one more device: a device the
// player adds opens the data the hub keeps. ErrNoSaves when the newest copy is not sealed or the
// copy changed since version was read.
func (s *Store) AddWrap(user string, version int64, device string, wrap []byte) error {
	if !userPattern.MatchString(user) {
		return ErrBadUser
	}
	defer s.lock(user)()

	versions, err := s.versions(user)
	if err != nil {
		return err
	}

	if len(versions) == 0 || versions[len(versions)-1] != version {
		return ErrNoSaves
	}

	keys, err := s.readKeys(user, version)
	if err != nil {
		return err
	}

	if keys == nil {
		return ErrNoSaves
	}

	keys.Wraps[device] = wrap

	return s.writeKeys(user, version, keys)
}

// RemoveWrap takes a device's wraps off every copy of the player: a device the player revokes
// opens none of their data the hub keeps.
func (s *Store) RemoveWrap(user, device string) error {
	if !userPattern.MatchString(user) {
		return ErrBadUser
	}
	defer s.lock(user)()

	versions, err := s.versions(user)
	if err != nil {
		return err
	}

	for _, version := range versions {
		keys, err := s.readKeys(user, version)
		if err != nil {
			return err
		}

		if keys == nil {
			continue
		}

		if _, ok := keys.Wraps[device]; !ok {
			continue
		}

		delete(keys.Wraps, device)

		if err := s.writeKeys(user, version, keys); err != nil { //coverage:ignore writeKeys in writable dir after readKeys succeeded
			return err
		}
	}

	return nil
}

func (s *Store) keysPath(user string, version int64) string {
	return filepath.Join(s.dir, fmt.Sprintf("%s.%d.keys.json", user, version))
}

func (s *Store) deleted(user string) bool {
	_, err := os.Stat(filepath.Join(s.dir, DeletedMark(user)))
	return err == nil
}

// Versions lists the user's stored copies, the newest first.
func (s *Store) Versions(user string) ([]Version, error) {
	if !userPattern.MatchString(user) {
		return nil, ErrBadUser
	}
	defer s.lock(user)()

	versions, err := s.versions(user)
	if err != nil {
		return nil, err
	}

	var out []Version

	for _, version := range slices.Backward(versions) {
		info, err := os.Stat(s.path(user, version))
		if err != nil { //coverage:ignore file disappeared between Glob and Stat under user lock
			continue
		}

		out = append(out, Version{Version: version, Size: info.Size()})
	}

	return out, nil
}

// Restore makes an older copy the user's newest again, as a new version, so the next session
// takes it; the copies in between stay. ErrNoSaves when there is no such copy.
func (s *Store) Restore(user string, version int64) (int64, error) {
	if !userPattern.MatchString(user) {
		return 0, ErrBadUser
	}
	defer s.lock(user)()

	src, err := os.Open(s.path(user, version))
	if errors.Is(err, os.ErrNotExist) {
		return 0, ErrNoSaves
	}

	if err != nil {
		return 0, err
	}

	defer func() { _ = src.Close() }()

	tmp, err := os.CreateTemp(s.dir, user+".*.tmp")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // a no-op once renamed

	_, err = io.Copy(tmp, src)
	if err == nil {
		err = tmp.Sync()
	}

	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err != nil { //coverage:ignore OS copy/sync/close failure on local temp file
		return 0, err
	}

	keys, err := s.readKeys(user, version)
	if err != nil {
		return 0, err
	}

	return s.store(user, tmp.Name(), keys)
}

// Open returns the newest copy of the user and its version; ErrNoSaves when there is none.
func (s *Store) Open(user string) (int64, *os.File, error) {
	version, _, f, err := s.OpenSealed(user)
	return version, f, err
}

// OpenSealed is Open with the copy's keys, read under the same lock; nil keys for a plain copy.
func (s *Store) OpenSealed(user string) (int64, *ArchiveKeys, *os.File, error) {
	if !userPattern.MatchString(user) {
		return 0, nil, nil, ErrBadUser
	}
	defer s.lock(user)()

	versions, err := s.versions(user)
	if err != nil {
		return 0, nil, nil, err
	}

	if len(versions) == 0 {
		return 0, nil, nil, ErrNoSaves
	}

	version := versions[len(versions)-1]

	keys, err := s.readKeys(user, version)
	if err != nil {
		return 0, nil, nil, err
	}

	f, err := os.Open(s.path(user, version))
	if err != nil { //coverage:ignore file disappeared or unreadable after versions() under user lock
		return 0, nil, nil, err
	}

	return version, keys, f, nil
}

func (s *Store) path(user string, version int64) string {
	return filepath.Join(s.dir, fmt.Sprintf("%s.%d.tar.gz", user, version))
}

// versions lists the stored versions of the user, oldest first.
func (s *Store) versions(user string) ([]int64, error) {
	matches, err := filepath.Glob(filepath.Join(s.dir, user+".*.tar.gz"))
	if err != nil {
		return nil, err
	}

	var versions []int64

	for _, m := range matches {
		v, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(m), user+"."), ".tar.gz"), 10, 64)
		if err == nil {
			versions = append(versions, v)
		}
	}

	slices.Sort(versions)

	return versions, nil
}

// Delete removes every version of the user's copy and their touch layouts; a user without them
// is no error.
func (s *Store) Delete(user string) error {
	if !userPattern.MatchString(user) {
		return ErrBadUser
	}
	defer s.lock(user)()

	if err := os.Remove(filepath.Join(s.dir, TouchLayoutsDir, user+".json")); err != nil && !errors.Is(err, os.ErrNotExist) { //coverage:ignore OS remove failure in writable dir
		return err
	}

	versions, err := s.versions(user)
	if err != nil {
		return err
	}

	for _, v := range versions {
		if err := os.Remove(s.path(user, v)); err != nil && !errors.Is(err, os.ErrNotExist) { //coverage:ignore OS remove failure in writable dir
			return err
		}

		if err := os.Remove(s.keysPath(user, v)); err != nil && !errors.Is(err, os.ErrNotExist) { //coverage:ignore OS remove failure in writable dir
			return err
		}
	}

	return nil
}
