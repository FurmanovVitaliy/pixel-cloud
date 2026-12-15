package link

import (
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
)

// TaskType defines the type of task message.
type TaskType string

// Task types.
const (
	TaskTypeStationLoad   TaskType = "PEREODIC_TASK_LOAD_UPDATE"
	TaskTypeGamesWithHash TaskType = "PEREODIC_TASK_LIBRARY_UPDATE"
	TaskTypeSessionEnded  TaskType = "SESSION_ENDED"
)

// TaskPayload is a marker interface for task payloads.
type TaskPayload interface {
	isTaskPayload()
}

// Task represents a task message to be sent to hub.
type Task struct {
	Type    TaskType
	Payload TaskPayload
}

// StationLoadPayload contains system load information.
type StationLoadPayload struct {
	Load monitoring.SystemLoad
}

// GamesWithHashPayload contains games library with hash.
type GamesWithHashPayload struct {
	Games []library.Game
	Hash  string
}

// SessionEndedPayload tells the hub a play session is over on the station.
type SessionEndedPayload struct {
	SessionID string
}

func (StationLoadPayload) isTaskPayload()   {}
func (GamesWithHashPayload) isTaskPayload() {}
func (SessionEndedPayload) isTaskPayload()  {}
