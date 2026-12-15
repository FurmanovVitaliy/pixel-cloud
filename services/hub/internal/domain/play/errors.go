package play

import (
	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

// Player, session, saves, and Steam errors returned by the play domain.
var (
	ErrFailedToGetGame             = apperror.New("play", "PL-002", "failed to get game")
	ErrGameNotFound                = apperror.New("play", "PL-009", "game not found")
	ErrFailedToGetOptimalStations  = apperror.New("play", "PL-010", "failed to get optimal stations")
	ErrNoOptimalStationsFound      = apperror.New("play", "PL-011", "no optimal stations found")
	ErrFailedToBindPlayerToStation = apperror.New("play", "PL-012", "failed to bind player to station")
	ErrFailedToStartPlaySession    = apperror.New("play", "PL-014", "station failed to start the play session stream")
	ErrStationSteamNotReady        = apperror.New("play", "PL-026", "the home PC is still getting Steam ready")
	ErrPlayerHasSession            = apperror.New("play", "PL-018", "the player is already playing another game")

	ErrPlayerAlreadyConnected = stations.ErrClientAlreadyAttached
	ErrUnauthenticated        = apperror.New("play", "PL-015", "the player is not authenticated")
	ErrForbidden              = apperror.New("play", "PL-016", "the player is not allowed to play")
	ErrAuthUnavailable        = apperror.New("play", "PL-017", "auth is unavailable")

	ErrUnknownGame         = library.ErrGameNotFound
	ErrNoStationsAvailable = stations.ErrNoStationsAvailable

	ErrPlayerInSession = apperror.New("play", "PL-020", "the player's play session is still open")
	ErrPlayerForgotten = apperror.New("play", "PL-021", "the player's data is deleted")

	ErrSteamNotLinked     = apperror.New("play", "PL-022", "the player has not linked a Steam account")
	ErrSteamLibraryHidden = apperror.New("play", "PL-023", "the player's Steam profile hides its games")
	ErrGameNotOwned       = apperror.New("play", "PL-024", "the player's Steam account does not own the game")
	ErrForeignSession     = apperror.New("play", "PL-025", "the play session belongs to another station")

	ErrPlaySessionNotFound = stations.ErrSignalingStreamNotFound
	ErrTooManyPlays        = apperror.New("play", "PL-040", "too many requests to play")
)
