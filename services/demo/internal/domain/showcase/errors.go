package showcase

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNoStation means no station is connected; the showcase is closed.
	ErrNoStation = errors.New("the showcase's station is not connected")
	// ErrBusy means another visitor holds the slot.
	ErrBusy = errors.New("someone is playing the showcase")
	// ErrUnknownGame means the station has no such game.
	ErrUnknownGame = errors.New("no such game in the showcase")
	// ErrNotFound means no session with this id and token, or it has ended.
	ErrNotFound = errors.New("no such showcase session")
	// ErrAttached means the session's visitor is connected already, from another tab.
	ErrAttached = errors.New("the showcase session is in use")
	// ErrStation means the station refused or did not answer; the session is gone.
	ErrStation = errors.New("the showcase's station failed")
)

// TooManyPlaysError means the client address started its sessions for this minute.
type TooManyPlaysError struct {
	RetryAfter time.Duration
}

func (e *TooManyPlaysError) Error() string {
	return fmt.Sprintf("too many showcase sessions from this address, retry after %s", e.RetryAfter)
}
