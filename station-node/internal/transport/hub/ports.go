package hub

import (
	"context"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
)

// Load is what the station reports of its load: the average for the periodic report, the current
// for the hub's command, measured anew first.
type Load interface {
	GetCurrentLoad() monitoring.SystemLoad
	GetAverageLoad() monitoring.SystemLoad
	ResetAndRecalculate(ctx context.Context)
}

// Library is the station's library of games, scanned in the hub's mode.
type Library interface {
	GetGames(ctx context.Context) ([]library.Game, string, error)
	ForceRescan(ctx context.Context) error
	SetMode(ctx context.Context, m mode.Mode) error
}

// Sessions runs the play sessions the hub asks for.
type Sessions interface {
	CreateSession(ctx context.Context, params sessions.CreateParams) (*sessions.Session, error)
	StartStreaming(ctx context.Context, sessionID string, sink streaming.SignalSink) error
	PauseSession(ctx context.Context, sessionID string) error
	StopSession(ctx context.Context, sessionID string) error
	HandleSignal(signal streaming.Signal) error
	OnSessionEnded(fn func(sessionID string))
	SetMode(m mode.Mode)
	// Health is what the station tells the hub of itself at registration.
	Health() sessions.Health
}
