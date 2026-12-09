package play

import (
	"context"
	"fmt"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

// Mode is the one mode the whole system runs in, set by the owner in the hub's config.
type Mode string

const (
	// ModeCircle means the games of the stations' folders, open to every player.
	ModeCircle Mode = "circle"
	// ModeSteam means the games of the stations' Steam libraries; a player plays those their own
	// Steam account owns.
	ModeSteam Mode = "steam"
)

// Credentials are the player's access token and login session.
type Credentials struct {
	AccessToken string
	SessionID   string
}

// Player is the player whom auth identified.
type Player struct {
	UserID   int64
	Username string
	SteamID  uint64
}

// DirectoryName is the directory of the player's data on the hub and stations.
func (p Player) DirectoryName() string {
	return fmt.Sprintf("user_%d", p.UserID)
}

// PlayerVerifier tells who a player is and whether their login session still holds.
type PlayerVerifier interface {
	VerifyPlayer(ctx context.Context, creds Credentials) (Player, error)
	LoginAlive(ctx context.Context, userID int64, session string) (bool, error)
}

// CallLimit counts a caller's calls and tells how long the caller must wait before the next one.
type CallLimit interface {
	Allow(ctx context.Context, caller string) (time.Duration, error)
}

// PlayerLocker provides mutual exclusion for a key (e.g. per-player or per-session lock).
type PlayerLocker interface {
	Lock(ctx context.Context, key string) (unlock func(), err error)
}

// WebRTCSignalingStream represents bidirectional signaling channels for a player's connection.
type WebRTCSignalingStream struct {
	SessionID         string
	StationName       string
	ClientToStationCh chan *stations.WebRTCSignalingMessage
	StationToClientCh chan *stations.WebRTCSignalingMessage
}

// BindPlayerInputDTO is the input for BindPlayer.
type BindPlayerInputDTO struct {
	Credentials Credentials
	GameID      string
	Lat         float64
	Lon         float64

	Platform  string
	InputType string

	InputVendor  string
	InputProduct string

	DisplayWidth  int
	DisplayHeight int
}

// CurrentPlayDTO is the player's own play session as the site shows it.
type CurrentPlayDTO struct {
	GameID       string
	Connected    bool
	LoginSession string
}

// SessionInfo is the metadata of an active play session.
type SessionInfo struct {
	SessionID    string
	StationName  string
	OwnerID      int64
	GameID       string
	LoginSession string
	Attached     bool
	CreatedAt    time.Time
}

// SessionRouter manages play session state and signaling message routing across hub instances.
type SessionRouter interface {
	CreateSession(ctx context.Context, sessionID, stationName string, ownerID int64, gameID, loginSession string, hostID int64) error
	GetSession(ctx context.Context, sessionID string) (SessionInfo, error)
	FindByOwner(ctx context.Context, ownerID int64) (SessionInfo, bool, error)
	ListSessions(ctx context.Context) ([]SessionInfo, error)
	SetLoginSession(ctx context.Context, sessionID, login string) error
	AttachClient(ctx context.Context, sessionID string) (*WebRTCSignalingStream, error)
	DetachClient(ctx context.Context, sessionID string) error
	CloseSession(ctx context.Context, sessionID string) error
	CloseStationSessions(ctx context.Context, stationName string) error
	SweepExpired(ctx context.Context) error
	RouteToClient(ctx context.Context, msg *stations.WebRTCSignalingMessage) error
	RouteToStation(ctx context.Context, msg *stations.WebRTCSignalingMessage) error
}

// AdminStationDTO is a station registered with this hub process.
type AdminStationDTO struct {
	Name           string
	Address        string
	ConnectedSince time.Time
	Load           stations.Load
	Games          int
	Available      bool
	Connected      bool
	Health         stations.Health
}

// AdminPlaySessionDTO is an open play session.
type AdminPlaySessionDTO struct {
	ID              string
	PlayerID        int64
	GameID          string
	GameName        string
	Station         string
	PlayerConnected bool
	Started         time.Time
}
