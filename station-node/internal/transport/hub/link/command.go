package link

// CommandType is the command type.
type CommandType string

// Command types.
const (
	CommandTypeRecalculateResources CommandType = "RECALCULATE_RESOURCES"
	CommandTypeCreatePlaySession    CommandType = "CREATE_PLAY_SESSION"
	CommandTypeStartPlaySession     CommandType = "START_PLAY_SESSION"
	CommandTypePausePlaySession     CommandType = "PAUSE_PLAY_SESSION"
	CommandTypeStopPlaySession      CommandType = "STOP_PLAY_SESSION"
)

// CommandPayload is the command payload.
type CommandPayload interface {
	isCommandPayload()
}

// Command is the command.
type Command struct {
	ID             string
	CommandType    CommandType
	CommandPayload CommandPayload
}

// CreatePlaySessionPayload is the create play session payload.
type CreatePlaySessionPayload struct {
	SessionID     string
	Username      string
	GameID        string
	GameName      string // the hub's catalog name of the game
	Platform      string
	InputType     string
	InputVendor   string
	InputProduct  string
	DisplayWidth  uint32
	DisplayHeight uint32
}

// SessionCommandPayload addresses an existing session: start, pause or stop it.
type SessionCommandPayload struct {
	SessionID string
}

func (CreatePlaySessionPayload) isCommandPayload() {}
func (SessionCommandPayload) isCommandPayload()    {}
