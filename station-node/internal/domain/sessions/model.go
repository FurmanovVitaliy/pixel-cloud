package sessions

import "time"

// Status is the status.
type Status string

const (
	// StatusWaiting means the session holds its slot and resources and waits for the player's
	// keys; it has no container yet.
	StatusWaiting Status = "SESSION_STATUS_WAITING"
	// StatusStarting means the player's data is being restored and the container started.
	StatusStarting Status = "SESSION_STATUS_STARTING"
	// StatusReady means the session container is up and streams into the station ports.
	StatusReady Status = "SESSION_STATUS_READY"
	// StatusStopping means the session is being torn down; it still holds its slot,
	// its user and its resources until the container is confirmed gone.
	StatusStopping Status = "SESSION_STATUS_STOPPING"
)

// Session is a running game session of one user.
type Session struct {
	ID          string
	Username    string
	GameID      string
	GameName    string
	Status      Status
	ContainerID string
	VideoPort   int
	AudioPort   int
	InputDevice string
	CreatedAt   time.Time
	// StartedAt is when the container started streaming; zero before.
	StartedAt time.Time
	// UserDir is the player's directory the container got; empty before the start.
	UserDir string
	// Clean: the session plays a clean profile of its own, the player's data never opened; Data:
	// the player's data was opened with their keys and goes back to the hub.
	Clean bool
	Data  bool
}

// CreateParams describes the session a user asks for.
type CreateParams struct {
	SessionID string
	Username  string
	GameID    string
	// GameName is the hub's catalog name of the game; the prefix is named after it so the
	// player's data matches on every station. Empty: the station's own name.
	GameName     string
	InputVendor  string
	InputProduct string
	// DisplayWidth and DisplayHeight are the player's screen in pixels, 0 when unknown.
	DisplayWidth  int
	DisplayHeight int
}

// Mount is a host directory bound into the session container.
type Mount struct {
	Source   string
	Target   string
	ReadOnly bool
	// Overlay mounts Source read only under a layer the container writes in instead: what it
	// writes stays in Overlay.Upper, Source is never changed.
	Overlay *Overlay
}

// Overlay is the writable layer of an overlay mount: Upper holds what the container writes, Work
// is overlayfs's own, on the same file system.
type Overlay struct {
	Upper string
	Work  string
}

// ContainerSpec is everything needed to start a session container.
// The meaning of Env is defined by station-node/docker/session/README.md.
type ContainerSpec struct {
	Name        string
	Image       string
	NetworkMode string
	Env         map[string]string
	Devices     []string
	// DeviceRules are docker --device-cgroup-rule values. A node that appears in a bind after
	// the container has started is not covered by --device.
	DeviceRules []string
	Mounts      []Mount
	// User runs the container's processes as "uid:gid", Groups adds supplementary group ids:
	// those of the devices passed in.
	User   string
	Groups []string
	// Locked drops every capability, forbids gaining privileges and makes the root file
	// system read-only with a tmpfs on /tmp.
	Locked bool
	// Unprivileged drops every capability and forbids gaining privileges, the root file system
	// left writable; Locked includes it.
	Unprivileged bool
	// ShmSize is the size of /dev/shm ("1g"); empty leaves docker's 64 MB.
	ShmSize string
	// PidsLimit caps the processes and threads of the container; Memory caps its memory
	// ("8g"). Zero and empty leave them unlimited.
	PidsLimit int
	Memory    string
	// Caps are the capabilities a locked container keeps.
	Caps []string
	// Entrypoint and Args replace what the image runs; empty leaves the image's own.
	Entrypoint string
	Args       []string
	// DNS are the resolvers of the container; empty leaves docker's.
	DNS []string
	// SecurityOpts are docker's --security-opt values beyond those Locked sets.
	SecurityOpts []string
}
