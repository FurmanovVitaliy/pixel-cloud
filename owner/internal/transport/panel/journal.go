package panel

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const journalFile = "journal.log"

// entry is one of the panel's actions. It names what was done, never a secret.
type entry struct {
	Time   string `json:"time"`
	Action string `json:"action"`
	// User is a user's id: their email is never written.
	User    int64  `json:"user,omitempty"`
	Invite  int64  `json:"invite,omitempty"`
	Role    string `json:"role,omitempty"`
	Station string `json:"station,omitempty"`
	Version int    `json:"version,omitempty"`
	Image   string `json:"image,omitempty"`
	File    string `json:"file,omitempty"`
	Error   string `json:"error,omitempty"`
}

// journal keeps the panel's actions in the owner's directory, one JSON line each.
type journal struct {
	path string
	mu   sync.Mutex
}

func (j *journal) add(e entry) error {
	e.Time = time.Now().UTC().Format(time.RFC3339)

	line, err := json.Marshal(e)
	if err != nil {
		return err
	}

	j.mu.Lock()
	defer j.mu.Unlock()

	f, err := os.OpenFile(filepath.Join(j.path, journalFile), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}

	_, err = f.Write(append(line, '\n'))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}

	return err
}

// last is up to n of the latest entries, the latest first.
func (j *journal) last(n int) ([]entry, error) {
	j.mu.Lock()
	defer j.mu.Unlock()

	f, err := os.Open(filepath.Join(j.path, journalFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	var entries []entry

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var e entry
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			e = entry{Action: "unreadable line", Error: err.Error()}
		}

		entries = append(entries, e)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	slices.Reverse(entries)

	if len(entries) > n {
		entries = entries[:n]
	}

	return entries, nil
}
