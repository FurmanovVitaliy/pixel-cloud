package stations

import (
	"fmt"
	"time"
)

// CommandType is a type for command types.
type CommandType string

// Command types.
const (
	CommandTypeRecalculateResources CommandType = "recalculate_resources"
	CommandTypeCreatePlaySession    CommandType = "create_play_session"
	CommandTypeStartPlaySession     CommandType = "start_play_session"
	CommandTypePausePlaySession     CommandType = "pause_play_session"
	CommandTypeStopPlaySession      CommandType = "stop_play_session"
)

// CommandStatus is the command status.
type CommandStatus string

// Command statuses.
const (
	CommandStatusPending   CommandStatus = "COMMAND_STATUS_PENDING"
	CommandStatusCompleted CommandStatus = "COMMAND_STATUS_COMPLETED"
	CommandStatusFailed    CommandStatus = "COMMAND_STATUS_FAILED"
	CommandStatusTimedOut  CommandStatus = "COMMAND_STATUS_TIMED_OUT"
)

// CommandPayload is a marker interface for basic type safety.
type CommandPayload interface {
	isCommandPayload()
}

// CommandMessage is a message for command writer.
type CommandMessage struct {
	ID       string
	Priority int32
	// Timeout is sent to the station in whole seconds; the station uses its own.
	Timeout     time.Duration
	MaxRetries  int32
	CommandType CommandType
	Payload     CommandPayload
}

// CommandResponse is the command response.
type CommandResponse struct {
	ID            string
	Status        CommandStatus
	ExecutionTime time.Duration
	ErrorMessage  string
	ErrorCode     string
}

// RecalculateResourcesPayload - payload for recalculate resources command.
type RecalculateResourcesPayload struct{}

func (RecalculateResourcesPayload) isCommandPayload() {} //coverage:ignore marker method

// CreatePlaySessionPayload - payload for create play session command: the station takes
// a game slot for the player and starts the session container.
type CreatePlaySessionPayload struct {
	GameID string
	// GameName is the catalog's name of the game; the station names the prefix after it.
	GameName  string
	Username  string
	SessionID string

	Platform  string
	InputType string

	InputVendor  string
	InputProduct string

	DisplayWidth  int
	DisplayHeight int
}

func (CreatePlaySessionPayload) isCommandPayload() {} //coverage:ignore marker method

// SessionCommandPayload - payload for start, pause and stop play session commands.
type SessionCommandPayload struct {
	SessionID string
}

func (SessionCommandPayload) isCommandPayload() {} //coverage:ignore marker method

// TypedCommandPayload is a generic constraint for command payloads.
type TypedCommandPayload interface {
	CommandPayload
	RecalculateResourcesPayload |
		CreatePlaySessionPayload |
		SessionCommandPayload
}

// CommandBuilder is a generic builder for command payloads.
type CommandBuilder[T TypedCommandPayload] struct {
	id       string
	priority int32
	timeout  time.Duration
	retries  int32
	cmdType  CommandType
}

// NewCommandBuilder creates a new command builder.
func NewCommandBuilder[T TypedCommandPayload](cmdType CommandType) *CommandBuilder[T] {
	return &CommandBuilder[T]{
		cmdType:  cmdType,
		priority: 5, // defaults; no timeout: the command service's applies
		retries:  3,
	}
}

// WithRetries sets how many times a command the station answered with a failure is
// sent again. Session commands use 0: repeating them is never safe.
func (b *CommandBuilder[T]) WithRetries(retries int32) *CommandBuilder[T] {
	b.retries = retries
	return b
}

// WithTimeout sets how long the hub waits for the station's answer.
func (b *CommandBuilder[T]) WithTimeout(timeout time.Duration) *CommandBuilder[T] {
	b.timeout = timeout
	return b
}

// Build builds the command message.
func (b *CommandBuilder[T]) Build(payload T) CommandMessage {
	return CommandMessage{
		ID:          b.id,
		Priority:    b.priority,
		Timeout:     b.timeout,
		MaxRetries:  b.retries,
		CommandType: b.cmdType,
		Payload:     payload,
	}
}

// ExtractPayload safely extracting payload from command message.
func ExtractPayload[T TypedCommandPayload](cmd CommandMessage) (T, error) {
	payload, ok := cmd.Payload.(T)
	if !ok {
		var zero T
		return zero, fmt.Errorf("invalid payload type, expected %T", zero)
	}

	return payload, nil
}
