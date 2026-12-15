package igdb

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// What IGDB returns for "elden", in its order.
var eldenTitles = []string{"Elden Ring Nightreign", "Elden Ring", "Elden Ring: Shadow of the Erdtree"}

// The catalog's first result is not the game unless the station's names say so.
func TestPick(t *testing.T) {
	t.Parallel()

	witcher := []string{"The Witcher 3: Wild Hunt - Blood and Wine", "The Witcher 3: Wild Hunt"}

	tests := []struct {
		name   string
		names  []string
		titles []string
		want   string
	}{
		{"the file's name without a space", []string{"eldenring", "elden"}, eldenTitles, "Elden Ring"},
		{"the full title", []string{"elden ring nightreign"}, eldenTitles, "Elden Ring Nightreign"},
		{"punctuation aside", []string{"elden ring shadow of the erdtree"}, eldenTitles, "Elden Ring: Shadow of the Erdtree"},
		{"an edition after the title", []string{"elden ring goty"}, eldenTitles, "Elden Ring"},
		{"the longest title before the edition", []string{"the witcher 3 wild hunt game of the year edition"}, witcher, "The Witcher 3: Wild Hunt"},
		{"an apostrophe", []string{"Baldurs Gate 3"}, []string{"Baldur's Gate 3"}, "Baldur's Gate 3"},
		{"a part of the title is not the game", []string{"elden"}, eldenTitles, ""},
		{"a sequel is not its predecessor", []string{"portal 2"}, []string{"Portal"}, ""},
		{"another game", []string{"eldenring"}, []string{"Elden Ring Nightreign"}, ""},
		{"nothing found", []string{"eldenring"}, nil, ""},
		{"no names", nil, eldenTitles, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			i, ok := pick(tt.names, tt.titles)
			if tt.want == "" {
				assert.False(t, ok)
				return
			}

			if assert.True(t, ok) {
				assert.Equal(t, tt.want, tt.titles[i])
			}
		})
	}
}
