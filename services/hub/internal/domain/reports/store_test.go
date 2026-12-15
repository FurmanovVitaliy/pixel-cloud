package reports_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/reports"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func report(station, session string, at time.Time) reports.Report {
	return reports.Report{
		Station: station, SessionID: session, Game: "The Witcher 2", Reason: "exit", ExitCode: 1, RanMs: 4000,
		Versions: map[string]string{"image": "sha256:abc"}, Files: []reports.File{{Name: "session.log", Tail: "gamescope died"}},
		At: at,
	}
}

// A report comes back whole by its id; the list has them without logs, the newest first.
func TestStore_PutListGet(t *testing.T) {
	t.Parallel()

	s, err := reports.NewStore(t.TempDir(), 10)
	require.NoError(t, err)

	t0 := time.UnixMilli(1_796_000_000_000)
	first, err := s.Put(report("station-1", "a", t0))
	require.NoError(t, err)
	second, err := s.Put(report("station-2", "b", t0.Add(time.Minute)))
	require.NoError(t, err)

	list, err := s.List()
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, second, list[0].ID)
	assert.Equal(t, first, list[1].ID)
	assert.Empty(t, list[0].Files)

	got, err := s.Get(first)
	require.NoError(t, err)
	assert.Equal(t, "The Witcher 2", got.Game)
	assert.Equal(t, []reports.File{{Name: "session.log", Tail: "gamescope died"}}, got.Files)
	assert.True(t, got.At.Equal(t0))
}

// Each station keeps its newest reports; another station's are not counted.
func TestStore_KeepsTheNewestOfEachStation(t *testing.T) {
	t.Parallel()

	s, err := reports.NewStore(t.TempDir(), 2)
	require.NoError(t, err)

	t0 := time.UnixMilli(1_796_000_000_000)
	for i, session := range []string{"a", "b", "c"} {
		_, putErr := s.Put(report("station-1", session, t0.Add(time.Duration(i)*time.Second)))
		require.NoError(t, putErr)
	}

	_, err = s.Put(report("station-2", "d", t0))
	require.NoError(t, err)

	list, err := s.List()
	require.NoError(t, err)

	var sessions []string
	for _, r := range list {
		sessions = append(sessions, r.SessionID)
	}

	assert.ElementsMatch(t, []string{"b", "c", "d"}, sessions)
}

// A station or session that is no file name, a report over MaxBytes and an id that leaves the
// directory are refused.
func TestStore_Refuses(t *testing.T) {
	t.Parallel()

	s, err := reports.NewStore(t.TempDir(), 2)
	require.NoError(t, err)

	_, err = s.Put(report("../etc", "a", time.Now()))
	require.ErrorIs(t, err, reports.ErrInvalid)

	_, err = s.Put(report("station-1", "a/b", time.Now()))
	require.ErrorIs(t, err, reports.ErrInvalid)

	big := report("station-1", "a", time.Now())
	big.Files = []reports.File{{Name: "x", Tail: strings.Repeat("x", reports.MaxBytes+1)}}
	_, err = s.Put(big)
	require.ErrorIs(t, err, reports.ErrInvalid)

	odd := report("station-1", "a", time.Now())
	odd.Reason = "<script>"
	_, err = s.Put(odd)
	require.ErrorIs(t, err, reports.ErrInvalid, "a reason is start or exit")

	many := report("station-1", "a", time.Now())
	many.Versions = map[string]string{}

	for i := range 17 {
		many.Versions[strings.Repeat("k", i+1)] = "v"
	}

	_, err = s.Put(many)
	require.ErrorIs(t, err, reports.ErrInvalid, "too many versions")

	long := report("station-1", "a", time.Now())
	long.Detail = strings.Repeat("d", reports.MaxBytes)
	_, err = s.Put(long)
	require.ErrorIs(t, err, reports.ErrInvalid, "the detail counts too")

	_, err = s.Get("../station-1/1796000000000-a")
	require.ErrorIs(t, err, reports.ErrNotFound)
	_, err = s.Get("station-1/1796000000000-missing")
	require.ErrorIs(t, err, reports.ErrNotFound)
}

// A station that registers under a new name each time still keeps no more than the total.
func TestStore_KeepsATotal(t *testing.T) {
	t.Parallel()

	s, err := reports.NewStore(t.TempDir(), 50)
	require.NoError(t, err)

	t0 := time.UnixMilli(1_796_000_000_000)
	for i := range 510 {
		_, putErr := s.Put(report(fmt.Sprintf("station-%d", i), "a", t0.Add(time.Duration(i)*time.Second)))
		require.NoError(t, putErr)
	}

	list, err := s.List()
	require.NoError(t, err)
	require.Len(t, list, 500)
	assert.Equal(t, "station-509", list[0].Station)
	assert.Equal(t, "station-10", list[len(list)-1].Station, "the oldest went")
}

func TestStore_EdgeCasesAndCorruptFiles(t *testing.T) {
	t.Parallel()

	base := t.TempDir()

	// NewStore fails when path is an existing file.
	blocker := filepath.Join(base, "not-a-dir")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))
	_, err := reports.NewStore(blocker, 1)
	require.Error(t, err)

	// keep < 1 clamps to 1; Put with zero At fills time.Now().
	dir := filepath.Join(base, "reports")
	s, err := reports.NewStore(dir, 0)
	require.NoError(t, err)

	zeroAt := report("station-1", "sess1", time.Time{})
	id, err := s.Put(zeroAt)
	require.NoError(t, err)
	got, err := s.Get(id)
	require.NoError(t, err)
	assert.False(t, got.At.IsZero())

	// Stray file and non-matching directory in root are ignored by trimAll and List.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("x"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".hidden"), 0o700))

	_, err = s.Put(report("station-1", "sess2", time.Now()))
	require.NoError(t, err)

	// Put fails when station path is a file instead of a directory.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "station-file"), []byte("x"), 0o600))

	_, err = s.Put(report("station-file", "sess1", time.Now()))
	require.Error(t, err)
	require.NoError(t, os.Remove(filepath.Join(dir, "station-file")))

	// Put fails when station directory is read-only (CreateTemp error).
	roStation := filepath.Join(dir, "station-ro")
	require.NoError(t, os.Mkdir(roStation, 0o500))
	t.Cleanup(func() { _ = os.Chmod(roStation, 0o700) })

	_, err = s.Put(report("station-ro", "sess1", time.Now()))
	require.Error(t, err)
	require.NoError(t, os.Chmod(roStation, 0o700))

	// Corrupt files inside a station directory: not gzip, bad JSON, unreadable file, and zero At in JSON.
	stDir := filepath.Join(dir, "station-1")
	require.NoError(t, os.WriteFile(filepath.Join(stDir, "1796000000001-badgz.json.gz"), []byte("not-gzip"), 0o600))

	_, err = s.Get("station-1/1796000000001-badgz")
	require.Error(t, err)

	var badJSONBuf bytes.Buffer

	zw := gzip.NewWriter(&badJSONBuf)
	_, _ = zw.Write([]byte("{bad-json"))
	require.NoError(t, zw.Close())
	require.NoError(t, os.WriteFile(filepath.Join(stDir, "1796000000002-badjson.json.gz"), badJSONBuf.Bytes(), 0o600))

	_, err = s.Get("station-1/1796000000002-badjson")
	require.Error(t, err)

	var noAtBuf bytes.Buffer

	zw2 := gzip.NewWriter(&noAtBuf)
	_, _ = zw2.Write([]byte(`{"station":"station-1","session_id":"noat","reason":"exit"}`))
	require.NoError(t, zw2.Close())
	require.NoError(t, os.WriteFile(filepath.Join(stDir, "1796000000003-noat.json.gz"), noAtBuf.Bytes(), 0o600))

	parsedNoAt, err := s.Get("station-1/1796000000003-noat")
	require.NoError(t, err)
	assert.Equal(t, int64(1796000000003), parsedNoAt.At.UnixMilli())

	unreadable := filepath.Join(stDir, "1796000000004-noperm.json.gz")
	require.NoError(t, os.WriteFile(unreadable, noAtBuf.Bytes(), 0o000))
	t.Cleanup(func() { _ = os.Chmod(unreadable, 0o600) })

	_, err = s.Get("station-1/1796000000004-noperm")
	require.Error(t, err)

	// List skips corrupt/unreadable files without failing.
	listed, err := s.List()
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(listed), 2)

	// Removing root dir makes List return an error.
	emptyDir := filepath.Join(base, "vanished")
	s2, err := reports.NewStore(emptyDir, 1)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(emptyDir))

	_, err = s2.List()
	require.Error(t, err)
}
