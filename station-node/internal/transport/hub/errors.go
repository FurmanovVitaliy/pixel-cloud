package hub

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// Errors returned by the station node.
var (
	ErrFailedToRegisterStation = apperror.New("station", "ST-001", "failed to register station")
)
