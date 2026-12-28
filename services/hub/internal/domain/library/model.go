package library

import (
	"strconv"
	"strings"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/google/uuid"
)

// ErrGameNotFound means the library has no game with this id.
var ErrGameNotFound = apperror.New("library-dao", "LD-001", "not found")

// Game is the game.
type Game struct {
	ID          string
	Name        string
	URL         string
	Poster      string
	Platform    string
	Rating      float32
	Summary     string
	Trailers    []string
	Screenshots []string
	Genres      []string
	ReleaseDate int32
	AgeRating   string
	Publisher   string
	Developer   string
	// SteamAppID is the game's Steam app id in the steam mode; 0 in the circle mode.
	SteamAppID uint32
	// Logo is a transparent title logo URL, populated from SteamGridDB when configured.
	Logo       string
	TimeToBeat TimeToBeat
}

// TimeToBeat is catalog metadata, in seconds. A zero estimate is unknown.
type TimeToBeat struct {
	Main, Extras, Complete uint32
}

// gameIDSpace is the namespace of the library's game ids.
var gameIDSpace = uuid.MustParse("94a62be6-be9f-43a4-898f-e34732291c03")

// SteamGameID is the id of the Steam game with the app id: the same each time a station brings
// the game, in this hub process and the next.
func SteamGameID(appID uint32) string {
	return uuid.NewSHA1(gameIDSpace, []byte("steam:"+strconv.FormatUint(uint64(appID), 10))).String()
}

// NamedGameID is the id of the game with the catalog name: games are one game by that name in
// the circle mode.
func NamedGameID(name string) string {
	return uuid.NewSHA1(gameIDSpace, []byte("name:"+SanitizeName(name))).String()
}

// SanitizeName is the name under which the library finds a game: a colon would split the
// game's Redis key.
func SanitizeName(name string) string {
	return strings.ReplaceAll(name, ":", " -")
}
