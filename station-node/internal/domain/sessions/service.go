package sessions

import (
	"context"
	"log/slog"
	"os"
	"regexp"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/mode"
)

const (
	// defaultContainerPrefix starts the name of every container the station makes, unless
	// Config.ContainerPrefix says otherwise.
	defaultContainerPrefix = "pixel-cloud-"
	// containerNamePrefix, after the station's prefix, names the session containers.
	containerNamePrefix = "session-"
	// openerNamePrefix names the short-lived containers of openToStation.
	openerNamePrefix = "open-"
	// openerTimeout bounds one of them.
	openerTimeout    = time.Minute
	containerHome    = "/home/player"
	containerGameDir = "/game"
	// containerSocketDir is where a container without network finds the sockets of its
	// RTP streams.
	containerSocketDir = "/run/pixelcloud"
	userDirPerm        = 0o755
	// cleanDirPrefix names the directory of a clean profile, which is the session's own.
	cleanDirPrefix = ".clean-"
	// launchTimeout bounds the start of a session once the player's keys came: the player's
	// data from the hub, then the container.
	launchTimeout = 5 * time.Minute
)

var (
	// The same rule the hub contract applies to usernames. The name becomes a directory
	// on the host, so it is checked here as well.
	usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_]{3,50}$`)
	// Session ids end up in the container name.
	sessionIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	nonSlugChars     = regexp.MustCompile(`[^a-z0-9]+`)
)

// Service owns the running sessions and the game slots of the station.
type Service struct {
	log *slog.Logger
	// steamInput isolates the uinput of a steam session; nil keeps Steam Input off.
	steamInput SteamInput
	// probes check the drivers for Health.
	probes    []Probe
	cfg       Config
	games     GameProvider
	resources Resources
	runner    ContainerRunner
	streamer  Streamer

	mu       sync.Mutex
	sessions map[string]*Session
	// devices holds the allocated resources of each session for its stream.
	devices map[string]sessionDevices
	// creating holds the users whose session is being created; they occupy a slot too.
	creating map[string]struct{}
	// waits holds the timer of each session that waits for its player.
	waits map[string]*time.Timer
	// generations counts the streams of each session, so that the end of a replaced
	// stream is not taken for the end of the current one.
	generations map[string]uint64
	stopped     bool
	// uplink is the station's way out the streaming sessions share.
	uplink *uplink

	ctx    context.Context //nolint:containedctx // the service's lifetime context, set by Start
	cancel context.CancelFunc
	wg     sync.WaitGroup
	// onEnded is told of every session that ended, once (OnSessionEnded).
	onEnded func(sessionID string)
	// reporter, when set, sends the hub the report of a failed session (report.go).
	reporter Reporter
	// saves, when set, carries the players' data to and from the hub (WithSaves).
	saves Saves
	// modes is the system's mode, which decides how a game runs.
	modes *mode.Switch
	// steamWanted asks for the station's Steam client to be updated now.
	steamWanted chan struct{}
	// spare is the next steam session's copies, made ahead, and the station's copies of the
	// library's runtimes they are made of (steam_ready.go).
	spare spareCopy
	// waiting holds what the start of each session needs.
	waiting map[string]*waiting
	// senders holds the keys channel of each session's current stream; sendMu keeps the
	// messages on it in the order of the states they tell.
	senders map[string]func([]byte) error
	sendMu  sync.Mutex
	// signInEvery is how often a trusted station looks whether Steam renewed the sign-in.
	signInEvery time.Duration
	// kernelLines and binaryVersion are where a report of a failed session reads the kernel's
	// journal and the station's version: readKernel and stationBinary, other ones in tests.
	kernelLines   func(ctx context.Context, since time.Time) []byte
	binaryVersion func() string
	// journalReadable tells Health whether kernelLines can read anything.
	journalReadable func() bool
	// encodersFound, when set, is told the codecs the session image encodes on the station's GPU
	// once Start found them (WithEncoders); encoders is what the check found so far, and
	// encodersRetry the pause after a check that failed.
	encodersFound func(codecs []string)
	encoders      encoders
	encodersRetry time.Duration
}

// waiting is what the start of a created session needs: the player's keys start it, or a clean
// profile.
type waiting struct {
	username string
	// spec is the container's, but for the player's directory, which the start gives.
	spec ContainerSpec
	// cancel and done are set once the start has begun; done is closed when it has ended.
	cancel context.CancelFunc
	done   chan struct{}
	// failure tells the player why the start failed.
	failure string
}

// sessionDevices are the resources a stream reads from and writes to.
type sessionDevices struct {
	listeners MediaPorts
	input     Pad
	// text is the channel to the container's text helper; nil without a socket directory
	// (network mode host).
	text *helperChannel
	// video is the channel to the container's encoder; nil likewise.
	video *videoControl
	// mic is the channel to the container's microphone helper; nil likewise.
	mic *helperChannel
	// cursor passes the game's cursor from the text helper to the player's page; nil likewise.
	cursor *cursorRelay
	// steamInput stops the session's uinput proxy. Nil when Steam Input stays off.
	steamInput func()
}

func (d sessionDevices) close() {
	d.text.close()
	d.video.close()
	d.mic.close()

	if d.steamInput != nil {
		d.steamInput()
	}
}

// New creates a session service.
func New(
	log *slog.Logger,
	cfg Config,
	games GameProvider,
	resources Resources,
	runner ContainerRunner,
	streamer Streamer,
) *Service {
	if cfg.ContainerPrefix == "" {
		cfg.ContainerPrefix = defaultContainerPrefix
	}

	return &Service{
		log:       log.With(slog.String("component", "sessions")),
		cfg:       cfg,
		games:     games,
		resources: resources,
		runner:    runner,
		streamer:  streamer,
		sessions:  make(map[string]*Session),
		devices:   make(map[string]sessionDevices),
		creating:  make(map[string]struct{}),

		waits:       make(map[string]*time.Timer),
		generations: make(map[string]uint64),
		modes:       mode.NewSwitch(),
		steamWanted: make(chan struct{}, 1),
		waiting:     make(map[string]*waiting),
		senders:     make(map[string]func([]byte) error),
		signInEvery: signInEvery,
		uplink:      newUplink(cfg.Video.StationBitrate),

		kernelLines:     readKernel,
		binaryVersion:   stationBinary,
		journalReadable: journalReadable,
		encodersRetry:   encodersRetry,
	}
}

// SetMode makes the station run games in the system's mode.
func (s *Service) SetMode(m mode.Mode) {
	s.modes.Set(m)

	if m == mode.Steam {
		s.wantSteam()
	}
}

// Start starts the session service.
func (s *Service) Start(ctx context.Context) error {
	s.ctx, s.cancel = context.WithCancel(ctx)

	// A starting station has no sessions: a session container still there was left by a
	// station that crashed, holds a slot and the player's devices, and nobody watches it.
	log := s.log

	removed, err := s.runner.RemoveByPrefix(ctx, s.cfg.ContainerPrefix+containerNamePrefix)
	if err != nil {
		log.ErrorContext(ctx, "failed to remove the session containers of a previous run", slog.Any("error", err))
	}

	if len(removed) > 0 {
		log.WarnContext(ctx, "removed session containers left by a previous run", slog.Int("count", len(removed)))
	}

	if _, err := s.runner.RemoveByPrefix(ctx, s.cfg.ContainerPrefix+steamUpdatePrefix); err != nil {
		log.ErrorContext(ctx, "failed to remove the Steam updates of a previous run", slog.Any("error", err))
	}

	s.removeSteamSessions(ctx)

	// The clean profiles a stopped station left behind.
	for _, dir := range named(s.cfg.UsersDir, cleanDirPrefix, "") {
		s.openToStation(ctx, dir)
		_ = os.RemoveAll(dir)
	}

	s.wg.Go(func() {
		s.keepSteamUpdated(s.ctx)
	})

	if s.encodersFound != nil && s.cfg.MaxSessions > 0 {
		s.wg.Go(func() {
			s.keepFindingEncoders(s.ctx)
		})
	}

	return nil
}

// Stop ends every running session and waits for their watchers.
func (s *Service) Stop() error {
	s.mu.Lock()

	s.stopped = true
	for id := range s.waits {
		s.disarmWaitLocked(id)
	}

	ids := make([]string, 0, len(s.sessions))
	for id := range s.sessions {
		ids = append(ids, id)
	}
	s.mu.Unlock()

	ctx := context.Background()
	for _, id := range ids {
		if err := s.StopSession(ctx, id); err != nil {
			s.log.Error("failed to stop session on shutdown",
				slog.String(fieldSessionID, id), slog.Any("error", err))
		}
	}

	if s.cancel != nil {
		s.cancel()
	}

	s.wg.Wait()

	if s.saves != nil {
		s.saves.Close(savesCloseWait)
	}

	return nil
}

// savesCloseWait is how long a stopping station waits for the players' data to reach the hub.
const savesCloseWait = 2 * time.Minute

// WithSaves makes sessions restore the player's data from the hub, opened with the player's
// keys, before the game starts, and send it there sealed when a session pauses and when it ends. Set it before Start.
func (s *Service) WithSaves(saves Saves) *Service {
	s.saves = saves
	return s
}

// WithDrivers sets the steam mode's input driver and the checks of the drivers Health runs.
func (s *Service) WithDrivers(steamInput SteamInput, probes ...Probe) *Service {
	s.steamInput, s.probes = steamInput, probes

	return s
}

// OnSessionEnded sets fn to be told of each session that ends, whatever ended it: the hub
// closes its side so the player may play again at once. fn must not block. Set it before
// Start.
func (s *Service) OnSessionEnded(fn func(sessionID string)) {
	s.onEnded = fn
}

// AvailableSlots returns how many more sessions the station can take.
func (s *Service) AvailableSlots() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return max(s.cfg.MaxSessions-len(s.sessions)-len(s.creating), 0)
}

// List returns the running sessions.
func (s *Service) List() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()

	sessions := make([]Session, 0, len(s.sessions))
	for _, session := range s.sessions {
		sessions = append(sessions, *session)
	}

	return sessions
}

// Log and error field names and values used across the package.
const (
	fieldSessionID = "session_id"
	fieldPath      = "path"
)
