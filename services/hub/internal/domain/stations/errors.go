package stations

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// Common services errors 1-10.
var (
	ErrStationRegistrationFailed = apperror.New("station-service", "SS-000", "station registration failed")
)

// Metadata service errors 11-20.
var (
	ErrFailedToUpdateLoad        = apperror.New("station-service", "SS-011", "failed to update load")
	ErrFailedToUpdateGames       = apperror.New("station-service", "SS-012", "failed to update games")
	ErrFailedToUnregister        = apperror.New("station-service", "SS-013", "failed to unregister station")
	ErrFailedToGetOptimalStation = apperror.New("station-service", "SS-014", "failed to get optimal station")
	ErrNoStationsAvailable       = apperror.New("station-service", "SS-015", "no stations available")
	ErrFailedToGetGames          = apperror.New("station-service", "SS-016", "failed to get station games")
	ErrFailedToGetGameSourceID   = apperror.New("station-service", "SS-017", "failed to get game source id")
	ErrFailedToListStations      = apperror.New("station-service", "SS-037", "failed to list stations")
)

// Command service errors 21-30.
var (
	ErrStationNotFound          = apperror.New("station-service", "SS-021", "station not found")
	ErrInvalidStationConnection = apperror.New("station-service", "SS-022", "invalid station connection")
	ErrCommandTimeout           = apperror.New("station-service", "SS-023", "command timeout")
	ErrMaxRetriesExceeded       = apperror.New("station-service", "SS-024", "maximum retry attempts exceeded")
	ErrStationBusy              = apperror.New("station-service", "SS-025", "station command channel is busy")
	ErrMissingCommandID         = apperror.New("station-service", "SS-026", "missing command id")
	ErrCommandNotFound          = apperror.New("station-service", "SS-027", "command not found")
	ErrInvalidPendingCommand    = apperror.New("station-service", "SS-028", "invalid pending command type")
	ErrStationMismatch          = apperror.New("station-service", "SS-029", "response station does not match expected station")
	ErrResponseAfterTimeout     = apperror.New("station-service", "SS-030", "response received after timeout")
	ErrResponseChannelBlocked   = apperror.New("station-service", "SS-031", "response channel blocked")
	ErrStationDisconnected      = apperror.New("station-service", "SS-036", "station command stream ended")
)

// Signaling service errors 31-40.
var (
	ErrSignalingStreamNotFound = apperror.New("station-service", "SS-038", "signaling stream not found")
	ErrSignalingStreamExists   = apperror.New("station-service", "SS-032", "signaling stream already exists")
	ErrSignalingTimeout        = apperror.New("station-service", "SS-033", "timeout sending signaling message")
	ErrStreamClosed            = apperror.New("station-service", "SS-034", "signaling stream is closed")
	ErrClientAlreadyAttached   = apperror.New("station-service", "SS-035", "a client is already connected to the signaling session")
)
