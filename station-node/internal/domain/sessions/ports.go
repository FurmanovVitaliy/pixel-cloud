package sessions

import (
	"context"
	"time"

	lib "github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
)

// GameProvider resolves a station game id into the scanned game.
type GameProvider interface {
	GetGameByID(ctx context.Context, id string) (lib.Game, error)
}

// Resources gives a session's player the ports of the session's stream and a virtual pad, and
// takes them back when the session ends.
type Resources interface {
	Take(ctx context.Context, user, padVendor, padProduct string) (Held, error)
	Give(ctx context.Context, user string) error
}

// Held is what a session holds while it runs.
type Held struct {
	Media MediaPorts
	Pad   Pad
}

// MediaPorts receive the session's RTP: the container sends to the ports, or, without network, to
// the unix sockets ListenOnUnixSockets binds; the stream reads them.
type MediaPorts interface {
	streaming.Media
	VideoPort() int
	AudioPort() int
	ListenOnUnixSockets(dir string) error
}

// Pad is the player's virtual pad in the session's container.
type Pad interface {
	EvdevPath() string
	HandleInput(ctx context.Context, data []byte)
	Feedback(send func(data []byte) error)
}

// Saves keeps the players' directories in step with the copy in the hub.
type Saves interface {
	// Restore brings the player's directory to the hub's copy if it is newer, opened with the
	// player's keys, and keeps the keys for the session's uploads.
	Restore(ctx context.Context, user string, keys saves.Keys) error
	// Upload sends the player's directory to the hub in the background; final ends the
	// session's Hold, and the directory goes once the hub has it.
	Upload(user string, final bool)
	// Hold keeps the player's directory while their session uses it.
	Hold(user string)
	// Let releases the hold of a session that never ran.
	Let(user string)
	// HasCopy reports whether the station has its own copy of the player's data.
	HasCopy(user string) bool
	// Close lets running uploads finish for up to wait.
	Close(wait time.Duration)
}

// ContainerRunner starts and stops session containers.
type ContainerRunner interface {
	// Run starts the container detached and returns its id.
	Run(ctx context.Context, spec ContainerSpec) (string, error)
	// Output runs the container to its end, removes it and gives what it printed; one that fails
	// is the error.
	Output(ctx context.Context, spec ContainerSpec) (string, error)
	// Wait blocks until the container exits.
	Wait(ctx context.Context, containerID string) error
	// WaitExit blocks until the container exits and gives its exit code, -1 when unknown.
	WaitExit(ctx context.Context, containerID string) (int, error)
	// Stop stops the container, giving it timeout to exit on its own.
	Stop(ctx context.Context, containerID string, timeout time.Duration) error
	// Remove kills and removes the container by id or name. A missing container is not an error.
	Remove(ctx context.Context, container string) error
	// RemoveByPrefix kills and removes every container whose name starts with prefix.
	RemoveByPrefix(ctx context.Context, prefix string) ([]string, error)
}

// Streamer connects the RTP of a session to the player over WebRTC.
type Streamer interface {
	Start(ctx context.Context, params streaming.StartParams) error
	HandleSignal(signal streaming.Signal) error
	// Stop returns only when the media of the session is no longer read.
	Stop(sessionID string)
}

// SteamInput gives a steam session a uinput of its own, where Steam makes its virtual pads; the
// driver publishes their event nodes into the session's directory under Dir.
type SteamInput interface {
	// Ready reports whether this PC can isolate a session's uinput.
	Ready() error
	// DirReady reports whether the published event nodes can be opened.
	DirReady() error
	// ValidID reports whether the session id names a node and a directory.
	ValidID(sessionID string) bool
	// Dir is the directory the session's event nodes are published into.
	Dir(sessionID string) string
	// Start runs the session's uinput and gives its device node and how to stop it.
	Start(sessionID string) (node string, stop func(), err error)
}

// Probe is a check of a driver the station runs sessions with; its error is a problem the owner
// sees in the panel.
type Probe struct {
	Name  string
	Check func() error
}
