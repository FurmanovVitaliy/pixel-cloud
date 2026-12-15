// Package reports keeps the stations' reports of failed sessions for the owner's panel: one gzipped JSON
// file each, under the station's directory, the newest Keep of each station.
package reports

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MaxBytes bounds a report, logs, detail and versions together: the tails are the station's to cut,
// a larger report is refused. maxVersions bounds the versions a report names; maxTotal the reports
// of all stations together — a station's name changes when it registers again, so keep per name
// alone would not bound them.
const (
	MaxBytes    = 512 << 10
	maxVersions = 16
	maxTotal    = 500
)

var (
	// ErrNotFound means there is no report of that id.
	ErrNotFound = errors.New("no such report")
	// ErrInvalid means the report names its station or session with characters a file name cannot take,
	// or its logs are larger than MaxBytes.
	ErrInvalid = errors.New("invalid report")

	namePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	idPattern   = regexp.MustCompile(`^([A-Za-z0-9_-]{1,64})/(\d{13})-([A-Za-z0-9_-]{1,64})$`)
)

// File is the end of one log of the session.
type File struct {
	Name string `json:"name"`
	Tail string `json:"tail"`
}

// Report is a failed session as its station saw it. ID and At are the hub's.
type Report struct {
	ID        string            `json:"-"`
	Station   string            `json:"station"`
	SessionID string            `json:"session_id"`
	Game      string            `json:"game"`
	AppID     uint32            `json:"app_id,omitempty"`
	Reason    string            `json:"reason"`
	Detail    string            `json:"detail,omitempty"`
	ExitCode  int32             `json:"exit_code"`
	RanMs     int64             `json:"ran_ms"`
	Versions  map[string]string `json:"versions,omitempty"`
	Files     []File            `json:"files,omitempty"`
	At        time.Time         `json:"at"`
}

// Store keeps the reports in Dir.
type Store struct {
	dir  string
	keep int
	mu   sync.Mutex
}

// NewStore opens dir, making it if needed; each station keeps its newest keep reports.
func NewStore(dir string, keep int) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("reports: %w", err)
	}

	if keep < 1 {
		keep = 1
	}

	return &Store{dir: dir, keep: keep}, nil
}

// Put keeps the report of station r.Station and gives its id; the station's oldest beyond keep go.
func (s *Store) Put(r Report) (string, error) {
	size := len(r.Game) + len(r.Reason) + len(r.Detail)
	for _, f := range r.Files {
		size += len(f.Tail) + len(f.Name)
	}

	for k, v := range r.Versions {
		size += len(k) + len(v)
	}

	if !namePattern.MatchString(r.Station) || !namePattern.MatchString(r.SessionID) || size > MaxBytes ||
		len(r.Versions) > maxVersions || (r.Reason != "start" && r.Reason != "exit") {
		return "", ErrInvalid
	}

	if r.At.IsZero() {
		r.At = time.Now()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Join(s.dir, r.Station)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("reports: %w", err)
	}

	base := fmt.Sprintf("%013d-%s", r.At.UnixMilli(), r.SessionID)
	if err := writeGzipJSON(filepath.Join(dir, base+".json.gz"), r); err != nil {
		return "", err
	}

	s.trim(dir)
	s.trimAll()

	return r.Station + "/" + base, nil
}

// trimAll removes the oldest reports of all stations beyond maxTotal, and the directories of
// stations left with none.
func (s *Store) trimAll() {
	stations, err := os.ReadDir(s.dir)
	if err != nil { //coverage:ignore dir was created at store open and Put
		return
	}

	type entry struct{ station, base string }

	var all []entry

	for _, st := range stations {
		if !st.IsDir() || !namePattern.MatchString(st.Name()) {
			continue
		}

		names := s.names(filepath.Join(s.dir, st.Name()))
		if len(names) == 0 {
			_ = os.Remove(filepath.Join(s.dir, st.Name()))
		}

		for _, base := range names {
			all = append(all, entry{st.Name(), base})
		}
	}

	if len(all) <= maxTotal {
		return
	}

	// The base starts with the time in milliseconds, 13 digits: the oldest sort first.
	slices.SortFunc(all, func(a, b entry) int { return strings.Compare(a.base, b.base) })

	for _, e := range all[:len(all)-maxTotal] {
		_ = os.Remove(filepath.Join(s.dir, e.station, e.base+".json.gz"))
	}
}

// trim removes the station's oldest reports beyond keep.
func (s *Store) trim(dir string) {
	names := s.names(dir)
	for len(names) > s.keep {
		_ = os.Remove(filepath.Join(dir, names[0]+".json.gz"))
		names = names[1:]
	}
}

// names are the station's reports, the oldest first.
func (s *Store) names(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil { //coverage:ignore dir was read from parent ReadDir
		return nil
	}

	var names []string

	for _, e := range entries {
		if base, ok := strings.CutSuffix(e.Name(), ".json.gz"); ok && e.Type().IsRegular() {
			names = append(names, base)
		}
	}

	slices.Sort(names)

	return names
}

// List gives every report without its logs, the newest first.
func (s *Store) List() ([]Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	stations, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("reports: %w", err)
	}

	var out []Report

	for _, st := range stations {
		if !st.IsDir() || !namePattern.MatchString(st.Name()) {
			continue
		}

		for _, base := range s.names(filepath.Join(s.dir, st.Name())) {
			r, err := s.read(st.Name() + "/" + base)
			if err != nil {
				continue
			}

			r.Files = nil
			out = append(out, r)
		}
	}

	slices.SortFunc(out, func(a, b Report) int { return b.At.Compare(a.At) })

	return out, nil
}

// Get gives the report of id with its logs.
func (s *Store) Get(id string) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.read(id)
}

func (s *Store) read(id string) (Report, error) {
	m := idPattern.FindStringSubmatch(id)
	if m == nil {
		return Report{}, ErrNotFound
	}

	f, err := os.Open(filepath.Join(s.dir, m[1], m[2]+"-"+m[3]+".json.gz"))
	if errors.Is(err, os.ErrNotExist) {
		return Report{}, ErrNotFound
	}

	if err != nil {
		return Report{}, fmt.Errorf("reports: %w", err)
	}

	defer func() { _ = f.Close() }()

	zr, err := gzip.NewReader(f)
	if err != nil {
		return Report{}, fmt.Errorf("reports: %s: %w", id, err)
	}

	var r Report
	if err := json.NewDecoder(zr).Decode(&r); err != nil {
		return Report{}, fmt.Errorf("reports: %s: %w", id, err)
	}

	r.ID = id
	if ms, err := strconv.ParseInt(m[2], 10, 64); err == nil && r.At.IsZero() {
		r.At = time.UnixMilli(ms)
	}

	return r, nil
}

// writeGzipJSON writes v to path through a temporary file, so a reader never sees half of it.
func writeGzipJSON(path string, v any) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".report-*")
	if err != nil {
		return fmt.Errorf("reports: %w", err)
	}

	zw := gzip.NewWriter(tmp)
	err = json.NewEncoder(zw).Encode(v)

	if closeErr := zw.Close(); err == nil {
		err = closeErr
	}

	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}

	if err != nil { //coverage:ignore OS close or atomic rename failure on local temp file
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("reports: %w", err)
	}

	return nil
}
