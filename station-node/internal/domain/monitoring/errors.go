package monitoring

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// ErrServiceAlreadyRunning is the err service already running.
var ErrServiceAlreadyRunning = apperror.New("monitoring.service", "MS-001", "service is already running")
