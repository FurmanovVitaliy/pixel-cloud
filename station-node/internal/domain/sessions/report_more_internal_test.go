package sessions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A base64 run with no path in it is a token; one with a word between slashes is a path.
func TestRedact_TellsAPathFromBase64(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "key <token>", redact("key Ab3+Cd4+Ef5+Gh6+Ij7+Kl8+Mn9="))
	assert.Equal(t, "/Proton9/steamapps/Witcher2Launcher-x64", redact("/Proton9/steamapps/Witcher2Launcher-x64"))
}

// The logs of a folder that is not there are none; of many, reportFiles; one the station cannot
// read is left out.
func TestReadTails_Limits(t *testing.T) {
	t.Parallel()

	assert.Nil(t, readTails(filepath.Join(t.TempDir(), "none")))

	dir := t.TempDir()
	for i := range reportFiles + 2 {
		require.NoError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d.log", i)), []byte("line\n"), 0o600))
	}

	assert.Len(t, readTails(dir), reportFiles)

	if os.Geteuid() != 0 {
		closed := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(closed, "game.log"), []byte("line\n"), 0))
		assert.Empty(t, readTails(closed))
	}
}

// The kernel's lines come from journalctl since the session's start; without a start, or when
// journalctl fails, none.
func TestReadKernel(t *testing.T) {
	assert.Nil(t, readKernel(context.Background(), time.Time{}))

	bin := t.TempDir()
	script := "#!/bin/sh\necho 'kernel: amdgpu: ring gfx timeout'\necho 'kernel: usb 1-1: new device'\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "journalctl"), []byte(script), 0o700))
	t.Setenv("PATH", bin)
	assert.Equal(t, "kernel: amdgpu: ring gfx timeout\n", string(readKernel(context.Background(), time.Now())))

	assert.True(t, journalReadable())

	t.Setenv("PATH", t.TempDir())
	assert.Nil(t, readKernel(context.Background(), time.Now()))
	assert.False(t, journalReadable())
}

// The station's version is the start of its binary's hash.
func TestStationBinary(t *testing.T) {
	t.Parallel()

	assert.Len(t, stationBinary(), 12)
}

type failingReporter struct{ got Report }

func (f *failingReporter) Report(_ context.Context, r Report) error {
	f.got = r
	return errors.New("hub down")
}

// A report carries the kernel's lines, cleaned; a hub that does not take it is logged.
func TestReport_KernelLinesAndAHubThatFails(t *testing.T) {
	t.Parallel()

	reporter := &failingReporter{}
	s := &Service{
		log: slog.New(slog.DiscardHandler), ctx: context.Background(), reporter: reporter,
		kernelLines:   func(context.Context, time.Time) []byte { return []byte("amdgpu at 198.51.100.20\n") },
		binaryVersion: func() string { return "test" },
	}

	s.report(&Session{ID: "s1", CreatedAt: time.Now()}, reasonExit, "", 1)
	require.Len(t, reporter.got.Files, 1)
	assert.Equal(t, kernelLog, reporter.got.Files[0].Name)
	assert.Equal(t, "amdgpu at <ip>\n", string(reporter.got.Files[0].Tail))
}
