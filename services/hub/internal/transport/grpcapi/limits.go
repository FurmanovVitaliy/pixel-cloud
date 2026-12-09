package grpcapi

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What a station may send, at most. A station is enrolled and checked by its address, but what it
// reports goes into Redis and to the players' pages: a broken or hostile one must not fill either.
const (
	maxStationGames = 5000
	maxNameLen      = 256  // a game's name, a place's name
	maxPathLen      = 1024 // a game's folder on the station
	maxURLLen       = 2048
	maxListItems    = 32  // trailers, screenshots, genres of a game
	maxShortLen     = 128 // a hash, a version, a session id
	maxProblems     = 16
	maxProblemLen   = 300
	maxVersions     = 16
	maxSlots        = 64
	maxNetworkMbit  = 1e6
)

// text is s as valid UTF-8 without control characters, cut to max runes.
func text(s string, maxRunes int) string {
	// A rune is at most 4 bytes: what lies past that is cut before any work on it. A rune cut in
	// two at the end goes with the broken UTF-8.
	if len(s) > maxRunes*utf8.UTFMax {
		s = s[:maxRunes*utf8.UTFMax]
	}

	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, s)

	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	return string([]rune(s)[:maxRunes])
}

// texts keeps at most maxItems of list, each through text.
func texts(list []string, maxItems, maxRunes int) []string {
	if len(list) > maxItems {
		list = list[:maxItems]
	}

	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, text(s, maxRunes))
	}

	return out
}

// percent is v in 0…100; anything else, NaN included, is 0.
func percent(v float32) float32 {
	if v >= 0 && v <= 100 {
		return v
	}

	return 0
}

// within is v when it lies in [lo, hi], NaN and infinities not; 0 otherwise.
func within(v, lo, hi float64) float64 {
	if v >= lo && v <= hi {
		return v
	}

	return 0
}

// slots is n, at most maxSlots.
func slots(n uint32) uint32 { return min(n, maxSlots) }

// network is v Mbit/s when it is a sane number; 0 otherwise.
func network(v float32) float32 {
	if !math.IsNaN(float64(v)) && v >= 0 && v <= maxNetworkMbit {
		return v
	}

	return 0
}

// versions keeps at most maxVersions entries, keys and values cut short.
func versions(in map[string]string) map[string]string {
	out := make(map[string]string, min(len(in), maxVersions))

	for k, v := range in {
		if len(out) == maxVersions {
			break
		}

		out[text(k, 32)] = text(v, maxShortLen)
	}

	return out
}
