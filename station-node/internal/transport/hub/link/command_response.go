package link

import "time"

// CommandStatus is the command status.
type CommandStatus string

// Command statuses.
const (
	CommandStatusPending   CommandStatus = "COMMAND_STATUS_PENDING"
	CommandStatusCompleted CommandStatus = "COMMAND_STATUS_COMPLETED"
	CommandStatusFailed    CommandStatus = "COMMAND_STATUS_FAILED"
	CommandStatusTimeout   CommandStatus = "COMMAND_STATUS_TIMEOUT"
)

// CommandResponsePayload is the command response payload.
type CommandResponsePayload interface {
	isCommandResponsePayload()
}

// CommandResponse is the command response.
type CommandResponse struct {
	ID                     string
	Status                 CommandStatus
	ErrorCode              string
	ErrorMessage           string
	ExecutionTime          time.Duration
	CommandResponsePayload CommandResponsePayload
}

// RecalculateResourcesResponsePayload is the recalculate resources response payload.
type RecalculateResourcesResponsePayload struct {
	CPUUsage    float32
	RAMUsage    float32
	GpuUsage    float32
	NetUsage    float32
	PlayerSlots uint32
}

func (RecalculateResourcesResponsePayload) isCommandResponsePayload() {}

// ErrorCodeSteamNotReady is the error code of a command that failed because the station is still
// downloading its Steam client: the hub tells the player so instead of "offline or busy".
const ErrorCodeSteamNotReady = "STEAM_NOT_READY"
