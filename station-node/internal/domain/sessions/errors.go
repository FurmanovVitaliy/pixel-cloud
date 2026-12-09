package sessions

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// Errors returned by the session service.
var (
	ErrSessionExists      = apperror.New("session-service", "SS-001", "session already exists")
	ErrSessionNotFound    = apperror.New("session-service", "SS-002", "session not found")
	ErrNoFreeSlots        = apperror.New("session-service", "SS-003", "no free game slots")
	ErrUserHasSession     = apperror.New("session-service", "SS-004", "user already has a session")
	ErrInvalidParams      = apperror.New("session-service", "SS-005", "invalid session parameters")
	ErrGameNotFound       = apperror.New("session-service", "SS-006", "game not found")
	ErrUserDirFailed      = apperror.New("session-service", "SS-007", "failed to prepare user directory")
	ErrAllocationFailed   = apperror.New("session-service", "SS-008", "failed to allocate session resources")
	ErrContainerStart     = apperror.New("session-service", "SS-009", "failed to start session container")
	ErrServiceStopped     = apperror.New("session-service", "SS-010", "session service is stopped")
	ErrResourcesNotUsable = apperror.New("session-service", "SS-011", "allocated resources are incomplete")
	ErrContainerStillRuns = apperror.New("session-service", "SS-012", "session container could not be stopped")
	ErrSessionStopping    = apperror.New("session-service", "SS-013", "session is already being stopped")
	ErrStreamStart        = apperror.New("session-service", "SS-014", "failed to start session stream")
	ErrSavesUnavailable   = apperror.New("session-service", "SS-015", "the player's data is not available from the hub")
	ErrSessionStarted     = apperror.New("session-service", "SS-016", "the session has been started already")
)
