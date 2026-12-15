package igdb

import (
	"strings"
	"unicode"
)

// editionWords are what a station's name may carry after the game's title: "Elden Ring GOTY",
// "The Witcher 3 Wild Hunt Game of the Year Edition".
var editionWords = map[string]bool{
	"goty": true, "game": true, "of": true, "the": true, "year": true, "edition": true,
	"deluxe": true, "complete": true, "definitive": true, "enhanced": true, "remastered": true,
	"gold": true, "ultimate": true, "digital": true, "directors": true, "cut": true, "hd": true,
	"gog": true,
}

// words splits a name into lowercase words of letters and digits; an apostrophe joins.
func words(name string) []string {
	name = strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(name))

	return strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// pick chooses among the titles the catalog found the one a station's names mean, and tells
// whether there is one. The catalog's search is fuzzy and ranks by its own relevance, so its
// first result is not taken on trust: a title is the game when it equals one of the
// names, spaces and punctuation aside ("eldenring" is "Elden Ring"), or when a name is the
// title followed by edition words only; of those the longest title wins. Anything else is
// not a match: a game without a card is better than a game with another's card.
func pick(names, titles []string) (int, bool) {
	for i, title := range titles {
		squashed := strings.Join(words(title), "")
		if squashed == "" {
			continue
		}

		for _, name := range names {
			if strings.Join(words(name), "") == squashed {
				return i, true
			}
		}
	}

	best, bestLen := -1, 0

	for i, title := range titles {
		titleWords := words(title)
		if len(titleWords) <= bestLen {
			continue
		}

		for _, name := range names {
			if titleThenEdition(words(name), titleWords) {
				best, bestLen = i, len(titleWords)
				break
			}
		}
	}

	return best, best >= 0
}

// titleThenEdition tells whether name is title followed by edition words only.
func titleThenEdition(name, title []string) bool {
	if len(title) == 0 || len(name) <= len(title) {
		return false
	}

	for i, word := range title {
		if name[i] != word {
			return false
		}
	}

	for _, word := range name[len(title):] {
		if !editionWords[word] {
			return false
		}
	}

	return true
}
