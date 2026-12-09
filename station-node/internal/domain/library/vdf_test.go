package library

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The parser reads escapes, bare values and a comment that ends the file; a key asked of a
// value, of nothing or of no node at all is absent.
func TestParseVDF_WhatItReads(t *testing.T) {
	t.Parallel()

	root, err := parseVDF("\"A\"\n{\n\t\"esc\"\t\"a\\nb\\tc\"\n\t\"bare\" 367520\n\t\"key\" \"first\"\n\t\"KEY\" \"second\"\n}\n// the end")
	require.NoError(t, err)

	a := root.child("A")
	assert.Equal(t, "a\nb\tc", a.str("esc"))
	assert.Equal(t, "367520", a.str("bare"))
	assert.Equal(t, "second", a.str("key"), "a repeated key keeps its last value")
	assert.Equal(t, []string{"esc", "bare", "key"}, a.keys)

	assert.Empty(t, a.str("none"))
	assert.Nil(t, a.child("esc").child("x"), "a value has no keys")

	var none *vdf
	assert.Nil(t, none.child("x"))
}

// Broken text is an error, never a hang or a crash.
func TestParseVDF_BrokenText(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"a block where a key goes": `{ "a" "b" }`,
		"a key with no value":      `"A" { "b" }`,
		"a key at the end":         `"A"`,
		"a stray }":                `}`,
		"a block not closed":       `"A" {`,
		"a string not closed":      `"A" "b`,
		"a backslash at the end":   `"A" "b\`,
		"a bad value":              `"A" "b" "c" {`,
		"nested too deep":          strings.Repeat(`"a" {`, maxVDFDepth+2),
	} {
		_, err := parseVDF(text)
		assert.Error(t, err, name)
	}
}
