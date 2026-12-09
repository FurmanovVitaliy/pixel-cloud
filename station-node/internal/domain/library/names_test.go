package library

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNamePrettifier(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		in  string
		out string
	}{
		"plain":            {in: "Half Life 2", out: "half life 2"},
		"camel case":       {in: "HalfLife", out: "half life"},
		"trailing digits":  {in: "Cyberpunk2077", out: "cyberpunk"},
		"brackets dropped": {in: "Game [Gold Edition]", out: "game"},
		"special chars":    {in: "My-Game_2020!", out: "my-game2020"},
		"extra spaces":     {in: "  A   B  ", out: "a b"},
		"words removed":    {in: "Game Crack Repack", out: "game"},
		"multi kept":       {in: "Multiplayer", out: "multiplayer"},
		"empty":            {in: "", out: ""},
		"punctuation":      {in: "Game #1: A&B v1.2/3 + C, D!", out: "game 1: ab v123 c d"},
		"kept marks":       {in: `Half-Life: "Alyx's"`, out: `half-life: "alyx's"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.out, NamePrettifier(tc.in))
		})
	}
}

func TestLevenshteinDistanceInPercent(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		a, b string
		out  int
	}{
		"identical":   {a: "hello", b: "hello", out: 100},
		"one edit":    {a: "kitten", b: "sitten", out: 84},
		"three edits": {a: "kitten", b: "sitting", out: 58},
		"empty a":     {a: "", b: "abc", out: 0},
		"empty b":     {a: "abc", b: "", out: 0},
		"both empty":  {a: "", b: "", out: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.out, LevenshteinDistanceInPercent(tc.a, tc.b))
		})
	}
}

func TestPlatformByExtantion(t *testing.T) {
	t.Parallel()

	for ext, want := range map[string]string{
		".exe":    "Windows",
		".nsp":    "Switch",
		".x86_64": "Linux",
		".bin":    "unknown",
		"":        "unknown",
		"exe":     "unknown",
	} {
		assert.Equal(t, want, PlatformByExtantion(ext), ext)
	}
}

func TestDirectoriesHashRecord(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.bin"), []byte("hello"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sub", "b.bin"), []byte("world!"), 0o600))

	first, err := DirectoriesHashRecord([]string{dir})
	require.NoError(t, err)
	second, err := DirectoriesHashRecord([]string{dir})
	require.NoError(t, err)
	assert.Equal(t, first, second, "the hash is stable for unchanged directories")

	// A skipped extension does not change the hash.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "skip.ini"), []byte("data"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "skip.ppbd"), []byte("data"), 0o600))
	skipped, err := DirectoriesHashRecord([]string{dir})
	require.NoError(t, err)
	assert.Equal(t, first, skipped)

	// A changed size does.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.bin"), []byte("hello world"), 0o600))
	changed, err := DirectoriesHashRecord([]string{dir})
	require.NoError(t, err)
	assert.NotEqual(t, first, changed)
}

func TestDirectoriesHashRecord_MissingDir(t *testing.T) {
	t.Parallel()
	_, err := DirectoriesHashRecord([]string{filepath.Join(t.TempDir(), "nope")})
	assert.Error(t, err)
}

// A failure marked Permanent ends the attempts at once, with the failure itself.
