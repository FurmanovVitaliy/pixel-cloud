package grpcapi

import (
	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"google.golang.org/grpc/codes"
)

// Errors returned by the hub API.
var (
	ErrInternal                  = apperror.New("hub-station-api", "API-000", "internal error")
	ErrStationRegistrationFailed = apperror.New("hub-station-api", "API-001", "station registration failed")
	ErrStationNotFound           = apperror.New("hub-station-api", "API-002", "station not found")
	ErrInvalidRequest            = apperror.New("hub-station-api", "API-003", "invalid request")
	ErrStationNotRegistered      = apperror.New("hub-station-api", "API-004", "station not registered")
	ErrUpdateGamesFailed         = apperror.New("hub-station-api", "API-005", "failed to update station games")
	ErrUpdateLoadFailed          = apperror.New("hub-station-api", "API-006", "failed to update station load")
)

// secondary errors.
var (
	ErrReceivedNilMessage        = apperror.New("hub-station-api", "API-007", "received nil message")
	ErrUnknownMessagePayloadType = apperror.New("hub-station-api", "API-008", "unknown message payload type")
	ErrGamesWithHashNil          = apperror.New("hub-station-api", "API-009", "games with hash is nil")
	ErrGamesHashRequired         = apperror.New("hub-station-api", "API-010", "games hash is required")
	ErrSystemLoadNil             = apperror.New("hub-station-api", "API-011", "system load is nil")
	ErrInvalidLoadMetricsValues  = apperror.New("hub-station-api", "API-012", "invalid load metrics values")
	ErrTaskMessageNil            = apperror.New("hub-station-api", "API-013", "task message is nil")
	ErrUnknownTaskPayloadType    = apperror.New("hub-station-api", "API-014", "unknown task payload type")
)

// game api errors.
var (
	ErrGameNotFound = apperror.New("hub-library-api", "API-036", "Game was removed from library or game ID is invalid").WithGRPCCode(codes.InvalidArgument)
)

// The check of a player's login: the gateway answers 401, 403 and 503.
var (
	ErrLoginRequired  = apperror.New("hub-gateway-api", "API-037", "log in to continue")
	ErrNotAllowed     = apperror.New("hub-gateway-api", "API-038", "your account may not do this; confirm your email first")
	ErrLoginUnchecked = apperror.New("hub-gateway-api", "API-039", "the login could not be checked; try again shortly")
)

// ErrTooManyRequests means the account asked more often than its limit lets; retry_after says in how
// many seconds it may again. The gateway answers 429.
var ErrTooManyRequests = apperror.New("hub-gateway-api", "API-040", "too many requests; try again shortly")

// signaling api errors.
var (
	ErrSessionNotFound  = apperror.New("hub-signaling-api", "API-015", "session not found")
	ErrInvalidSessionID = apperror.New("hub-signaling-api", "API-016", "invalid or missing session_id")
	ErrNoFreeStation    = apperror.New("hub-signaling-api", "API-017", "no station with the game is free")
	ErrPlayerBusy       = apperror.New("hub-signaling-api", "API-018", "you are already playing another game")
	// ErrSavesForbidden: the station does not host the player.
	ErrSavesForbidden = apperror.New("hub-station-api", "API-019", "the station does not host this player")
	// ErrForeignStation: the caller names a station that registered from another address.
	ErrForeignStation = apperror.New("hub-station-api", "API-020", "the station registered from another address")
	// The steam mode's refusals to start a game; the client tells them apart by
	// their codes.
	ErrSteamNotLinked     = apperror.New("hub-signaling-api", "API-021", "link your Steam account to play")
	ErrSteamLibraryHidden = apperror.New("hub-signaling-api", "API-022", "your Steam profile hides your games")
	ErrGameNotOwned       = apperror.New("hub-signaling-api", "API-023", "your Steam account does not own this game")
	// ErrStationSteamNotReady: the home PC is downloading its Steam client; try again shortly.
	ErrStationSteamNotReady = apperror.New("hub-signaling-api", "API-024", "the home PC is still getting Steam ready")
	// The player's keys.
	ErrBadPlayerDevice  = apperror.New("hub-signaling-api", "API-025", "the device is not one the hub can keep")
	ErrNoPlayerDevice   = apperror.New("hub-signaling-api", "API-026", "no such device")
	ErrLastPlayerDevice = apperror.New("hub-signaling-api", "API-027", "the last device stays: without one your data opens no more")
	ErrCopyChanged      = apperror.New("hub-signaling-api", "API-028", "your data changed meanwhile; try again")
	ErrOlderArchive     = apperror.New("hub-signaling-api", "API-029", "the archive version is not newer than the hub's copy")
	ErrNotSigned        = apperror.New("hub-signaling-api", "API-031", "your identity key did not sign this")
	// ErrRecoveryFailed: the recovery file does not open the account, or its challenge is used or
	// expired; the same for an email of no account.
	ErrRecoveryFailed = apperror.New("hub-signaling-api", "API-034", "this recovery file does not open this account")
	// ErrWrongPassword: a new recovery file is made only with the player's password.
	ErrWrongPassword = apperror.New("hub-signaling-api", "API-035", "the password is wrong")
	// ErrSavesNotSealable: a sealed upload without the player's wraps for its version.
	ErrSavesNotSealable = apperror.New("hub-station-api", "API-030", "the player's browser gave no keys for this upload")
	// ErrSavesNotSealed: a plain upload of a player who has keys.
	ErrSavesNotSealed = apperror.New("hub-station-api", "API-032", "the player's data must come sealed under their key")
	// ErrOlderSignIn: the browser gave a Steam sign-in no newer than the hub's.
	ErrOlderSignIn = apperror.New("hub-signaling-api", "API-033", "the hub has a newer Steam sign-in")
)

// station enrollment and owner admin api errors.
var (
	ErrBadInstallCode      = apperror.New("hub-enroll-api", "API-041", "bad install code").WithGRPCCode(codes.PermissionDenied)
	ErrEnrollNameTaken     = apperror.New("hub-enroll-api", "API-042", "station name is already taken").WithGRPCCode(codes.AlreadyExists)
	ErrEnrollUnknown       = apperror.New("hub-enroll-api", "API-043", "unknown station").WithGRPCCode(codes.NotFound)
	ErrEnrollNotPending    = apperror.New("hub-admin-api", "API-044", "station is not pending").WithGRPCCode(codes.FailedPrecondition)
	ErrEnrollNotAccepted   = apperror.New("hub-admin-api", "API-045", "station is not accepted").WithGRPCCode(codes.FailedPrecondition)
	ErrEnrollNotBanned     = apperror.New("hub-admin-api", "API-046", "station is not banned").WithGRPCCode(codes.FailedPrecondition)
	ErrPlaySessionNotFound = apperror.New("hub-admin-api", "API-047", "no such play session").WithGRPCCode(codes.NotFound)
	ErrPlayerInSession     = apperror.New("hub-admin-api", "API-048", "the player's play session is still open; try again once it has stopped").WithGRPCCode(codes.FailedPrecondition)
	ErrPlayerForgotten     = apperror.New("hub-admin-api", "API-049", "the player's data is deleted").WithGRPCCode(codes.FailedPrecondition)
	ErrNoSavesCopy         = apperror.New("hub-admin-api", "API-050", "no such copy").WithGRPCCode(codes.NotFound)
)
