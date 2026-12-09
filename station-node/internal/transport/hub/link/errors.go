package link

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// Hub Communication Errors.
var (
	// Connection errors.
	ErrFailedToConnectToHub      = apperror.New("station-communication", "COMM-001", "failed to connect to hub")
	ErrStationRegistrationFailed = apperror.New("station-communication", "COMM-002", "station registration failed")
	ErrHubRejectedConnection     = apperror.New("station-communication", "COMM-003", "hub rejected connection")

	// Message transmission errors.
	ErrMessageSendFailed         = apperror.New("station-communication", "COMM-004", "failed to send message")
	ErrMessageReceiveFailed      = apperror.New("station-communication", "COMM-005", "failed to receive message")
	ErrCommandResponseSendFailed = apperror.New("station-communication", "COMM-006", "failed to send command response")

	// Stream management errors.
	ErrStreamNotEstablished = apperror.New("station-communication", "COMM-007", "stream not established")
	ErrStreamClosed         = apperror.New("station-communication", "COMM-008", "stream closed unexpectedly")
)
