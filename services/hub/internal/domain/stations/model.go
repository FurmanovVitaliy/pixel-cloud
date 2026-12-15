package stations

import (
	"context"
	"time"
)

// CommandWriter is a writer for command messages.
type CommandWriter interface {
	Send(ctx context.Context, msg CommandMessage) error
	Close() error
}

// SignalingWriter is the signaling writer.
type SignalingWriter interface {
	Send(ctx context.Context, msg WebRTCSignalingMessage) error
	Close() error
}

// Geo is the geo.
type Geo struct {
	Country  string
	Region   string
	City     string
	Timezone string
	Lon      float64
	Lat      float64
}

// GeoLocation represents a station location with distance from a reference point.
type GeoLocation struct {
	StationID string
	Distance  float64
	Longitude float64
	Latitude  float64
}

// Load is the load.
type Load struct {
	CPU         float32
	RAM         float32
	GPU         float32
	NET         float32
	PlayerSlots uint32
}

// Game is the game.
type Game struct {
	ID       string
	SourceID string
}

// Station is a station model.
type Station struct {
	ID string
	// Address is the network address the station registered from. Through WireGuard a peer
	// cannot send from another peer's address, so the station's name is honored only from it.
	// It lives in memory only.
	Address string
	// ConnectedAt is when the station registered with this hub process; in memory only.
	ConnectedAt time.Time
	Games       []Game
	LibraryHash string
	Load        Load
	Geo         Geo
	Connected   bool
	Available   bool
	// Health is what the station said of itself at registration; in memory only.
	Health          Health
	CommandWriter   CommandWriter
	SignalingWriter SignalingWriter
}

// Health is what a station runs on and what of it is not ready, for the owner's panel.
type Health struct {
	Versions map[string]string
	Problems []string
}

// NewStation creates a new station.
func NewStation(id string, geo Geo, load Load, games []Game, libraryHash string) Station {
	return Station{
		ID:            id,
		Geo:           geo,
		Load:          load,
		Games:         games,
		LibraryHash:   libraryHash,
		Connected:     false,
		Available:     false,
		CommandWriter: nil,
	}
}
