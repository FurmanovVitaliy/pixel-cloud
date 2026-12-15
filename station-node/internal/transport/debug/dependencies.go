package debug

import (
	"context"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
)

// Dependencies holds all dependencies needed for debug API.
type Dependencies struct {
	MonitoringService Load
	ScannerService    Library
	SessionService    Sessions
}

// Load is the station's current load.
type Load interface {
	GetCurrentLoad() monitoring.SystemLoad
}

// Library is the station's library of games.
type Library interface {
	GetGames(ctx context.Context) ([]library.Game, string, error)
	ForceRescan(ctx context.Context) error
}

// Sessions runs play sessions without the hub.
type Sessions interface {
	CreateSession(ctx context.Context, params sessions.CreateParams) (*sessions.Session, error)
	Launch(ctx context.Context, sessionID string, keys *saves.Keys, signIn sessions.SteamSignIn) (*sessions.Session, error)
	StartStreaming(ctx context.Context, sessionID string, sink streaming.SignalSink) error
	StopSession(ctx context.Context, sessionID string) error
	HandleSignal(signal streaming.Signal) error
	List() []sessions.Session
	AvailableSlots() int
}
