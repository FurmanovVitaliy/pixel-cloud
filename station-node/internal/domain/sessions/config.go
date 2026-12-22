package sessions

import (
	"time"
)

// VideoConfig is the video config.
type VideoConfig struct {
	Width     int
	Height    int
	MaxHeight int
	FPS       int
	// Bitrate is what the encoder starts at and the most a player gets; MinBitrate is the
	// least the player's browser may bring it down to. Both in kbit/s.
	Bitrate    int
	MinBitrate int
	// StationBitrate is what all the sessions' video shares while two or more stream.
	StationBitrate int
	GOP            int
	PacketSize     int
	Profile        string
	// H265 and AV1 are for the stream; the container builds the encoders the GPU has (WithEncoders).
	H265 bool
	AV1  bool
	// FECMedia and FECRepair are for the stream as well.
	FECMedia  uint32
	FECRepair uint32
}

// qhd is the picture of a large screen: 1440p.
const qhdWidth, qhdHeight = 2560, 1440

// sizeFor is the picture a session renders for a player's screen of w×h pixels: 2560×1440 when
// the station allows it (MaxHeight) and the screen has as many pixels either way round, otherwise
// the station's Width×Height.
func (c VideoConfig) sizeFor(w, h int) (int, int) {
	long, short := max(w, h), min(w, h)
	if c.MaxHeight >= qhdHeight && c.Height < qhdHeight && long >= qhdWidth && short >= qhdHeight {
		return qhdWidth, qhdHeight
	}

	return c.Width, c.Height
}

// AudioConfig is the audio config.
type AudioConfig struct {
	Bitrate int
	FrameMs int
}

// Config is the config.
type Config struct {
	// ContainerPrefix starts the name of every container the station makes, and at its start it
	// removes those left behind: a second station on the same docker (the stream bench) has its
	// own, so neither removes the other's; empty is pixel-cloud-.
	ContainerPrefix string
	MaxSessions     int
	Image           string
	UsersDir        string
	// LogsDir gets the logs of the last session that ended; empty keeps none.
	LogsDir    string
	RenderNode string
	// CardNode is the primary node of the same GPU; gamescope refuses a GPU without it.
	CardNode string
	// MediaDriver names the encoder backend passed to the session container (for example "vaapi" or "software").
	MediaDriver string
	// NetworkMode "none" keeps the game off every network: the container sends its RTP
	// through unix sockets bound in SocketDir. Any other value is passed to docker
	// and the RTP goes to RTPHost over UDP.
	NetworkMode string
	SocketDir   string
	RTPHost     string
	// GameUID and GameGID are the user the game runs as; zero means the station's own. A
	// separate user keeps a game that escapes its container out of the station's docker
	// group; the users and socket directories are then shared through GameGID.
	GameUID, GameGID int
	// PidsLimit caps the processes and threads of a session, Memory its memory ("8g");
	// zero and empty leave them unlimited.
	PidsLimit   int
	Memory      string
	StopTimeout time.Duration
	// StartTimeout is how long a new session waits for its player to start streaming.
	StartTimeout time.Duration
	// ReconnectTimeout is how long a session without a stream waits for its player to
	// come back after a pause or a dropped connection. Zero timeouts disable the wait.
	ReconnectTimeout time.Duration
	Video            VideoConfig
	Audio            AudioConfig
	// Steam: the session of the steam mode; empty Image runs no game in it.
	Steam SteamConfig
	// SteamDir keeps the station's Steam client and the copies of it the steam mode's sessions
	// run; empty, the steam mode has no Steam.
	SteamDir string
	// ShaderCacheDir keeps the shaders the station's games compiled, for every later session;
	// empty, a session compiles them anew.
	ShaderCacheDir string
}

// SteamConfig means the steam mode's session is the session image, with the Steam client it carries,
// on the docker network Network. The game's RTP still comes through the sockets of
// SocketDir.
type SteamConfig struct {
	Network string
	// DNS are the resolvers of the steam mode's containers: the station's own is on its local
	// network, which Network closes to them.
	DNS []string
	// Seccomp is the profile of the steam mode's containers; empty runs them without one.
	Seccomp string
}

// steamShmSize is /dev/shm of a steam mode session: Steam's web helper, which draws its
// windows, fills docker's 64 MB and stops drawing.
const steamShmSize = "1g"

// securityOpts let Steam make the namespaces of its runtime and of its web helper's sandbox,
// and mount the runtime's own /proc: the profile Seccomp allows the namespace calls
// Docker's default keeps from a container without privileges.
func (c SteamConfig) securityOpts() []string {
	seccomp := "unconfined"
	if c.Seccomp != "" {
		seccomp = c.Seccomp
	}

	return []string{"seccomp=" + seccomp, "apparmor=unconfined", "systempaths=unconfined"}
}
