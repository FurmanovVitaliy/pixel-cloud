package confkit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testConfig struct {
	On      bool   `yaml:"on" env-default:"true"`
	Guesses int    `yaml:"guesses" env-default:"32"`
	Path    string `yaml:"path" env-default:"/default"`
	Nested  struct {
		On   bool   `yaml:"on" env-default:"true"`
		Name string `yaml:"name" env-default:"nested"`
	} `yaml:"nested"`
}

func loadText(t *testing.T, text string) *testConfig {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))

	cfg, err := Load[testConfig](path)
	require.NoError(t, err)

	return cfg
}

// A value the file states wins over the default, the zero ones too: false, 0 and "" turn a
// default off instead of reading as unset.
func TestLoad_TheFileWinsOverTheDefaults(t *testing.T) {
	t.Parallel()

	cfg := loadText(t, "on: false\nguesses: 0\npath: ''\nnested:\n  on: false\n  name: given\n")

	assert.False(t, cfg.On)
	assert.Zero(t, cfg.Guesses)
	assert.Empty(t, cfg.Path)
	assert.False(t, cfg.Nested.On)
	assert.Equal(t, "given", cfg.Nested.Name)
}

// A field the file leaves out takes its default, nested ones too.
func TestLoad_WhatTheFileLeavesOutTakesTheDefault(t *testing.T) {
	t.Parallel()

	cfg := loadText(t, "nested:\n  name: given\n")

	assert.True(t, cfg.On)
	assert.Equal(t, 32, cfg.Guesses)
	assert.Equal(t, "/default", cfg.Path)
	assert.True(t, cfg.Nested.On)
	assert.Equal(t, "given", cfg.Nested.Name)
}

func TestLoad_ABrokenFileIsAnError(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("on: [\n"), 0o600))

	_, err := Load[testConfig](path)
	require.Error(t, err)
}
