package showcase

import (
	"context"
	"time"
)

// Station is the showcase's station while it is connected.
type Station interface {
	// Command runs cmd on the station and returns once the station answered it.
	Command(ctx context.Context, cmd Command) error
}

// CommandKind is what a command asks of the station.
type CommandKind int

const (
	// CommandCreate prepares a session: the station takes the slot and the game.
	CommandCreate CommandKind = iota + 1
	// CommandStart starts the game and the stream once the visitor is connected.
	CommandStart
	// CommandPause keeps the session while the visitor is away.
	CommandPause
	// CommandStop ends the session.
	CommandStop
)

// Command is one command to the station.
type Command struct {
	Kind      CommandKind
	SessionID string
	// GameID, GameName, Username and Env are set on CommandCreate only.
	GameID   string
	GameName string
	Username string
	Env      PlayerEnv
}

// PlayerEnv is what the visitor's browser tells of its screen and input. Platform and
// InputType carry the values of the station protocol's enums.
type PlayerEnv struct {
	Platform      int32
	InputType     int32
	DisplayWidth  int32
	DisplayHeight int32
	InputVendor   string
	InputProduct  string
}

// Game is a game the station reported: its own id, name and folder.
type Game struct {
	ID     string
	Name   string
	Folder string
}

// Card is what the catalog shows of a game: the station names its games, the config
// describes them. Match is a part of the game's name or folder, in any case.
type Card struct {
	Match       string
	Name        string
	URL         string
	Poster      string
	Screenshots []string
	Rating      float32
	Summary     string
	Genres      []string
	ReleaseDate int32
	AgeRating   string
	Publisher   string
	Developer   string
}

// Entry is a game of the catalog: the station's game with its card.
type Entry struct {
	Game Game
	Card Card
}

// Limits are the showcase's limits.
type Limits struct {
	// SessionDuration is the longest a session lives.
	SessionDuration time.Duration
	// DisconnectTimeout is how long a session waits for its visitor: after the bind, and
	// after the visitor left.
	DisconnectTimeout time.Duration
	// PlaysPerMinute bounds the sessions one client address starts in a minute.
	PlaysPerMinute int
}

// Bound is a session the visitor holds.
type Bound struct {
	SessionID string
	// Token is the visitor's proof: shown once, kept only as a hash.
	Token     string
	ExpiresAt time.Time
}
