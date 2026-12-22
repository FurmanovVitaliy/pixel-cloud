package app

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/adapters/hubreports"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/adapters/hubsaves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/adapters/rtp"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/monitoring"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/streaming"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/input/gamepad"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/debug"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/transport/hub/link"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
	"github.com/pion/webrtc/v4"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcclient"
)

// Service is the service.
type Service interface {
	Start(ctx context.Context) error
	Stop() error
}

// App is the app.
type App struct {
	cfg *config.Config
	log *slog.Logger

	// Services start in this order and stop in the reverse one: the station stops taking the hub's
	// commands before the sessions end.
	Services []Service

	resources interface {
		Close(ctx context.Context) error
	}
	clients *grpcclient.GRPCClientManager
}

// Close is the end of the station once its services stopped: what a session that failed to stop
// still holds goes back to its allocator, and the connections to the hub close.
func (a *App) Close(ctx context.Context) error {
	err := a.resources.Close(ctx)
	a.clients.Close()

	return err
}

// New builds the station's services and their dependencies from the configuration; it starts
// nothing. A dependency it cannot build is the error.
//
//nolint:gocyclo // refactor: split when the station is refactored
func New(log *slog.Logger, cfg *config.Config) (*App, error) {
	services := make([]Service, 0)

	// The library lives in memory and is rebuilt by the scan at every start.
	gamesStorage := library.NewGames()
	hashStorage := library.NewHash()

	// What a session holds: the ports of its stream and the player's virtual pad.
	pads := gamepad.NewPads(log, uinputPath)
	if err := pads.Load(cfg.Resources.ControllersDir); err != nil {
		return nil, fmt.Errorf("gamepad descriptions: %w", err)
	}

	ports := rtp.NewPool(log)
	if err := ports.Load(context.Background(), cfg.Resources.ListenersFile); err != nil {
		return nil, fmt.Errorf("port description %s: %w", cfg.Resources.ListenersFile, err)
	}

	res := newResources(ports, pads)

	// Configure app services
	//!Monitoring service
	monitoringService := monitoring.New(log, (*monitoring.Config)(&cfg.Monitoring))
	services = append(services, monitoringService)
	//!Scanner service
	scannerService, err := library.New(log, (*library.Config)(&cfg.Scanner),
		(*library.SearchConfig)(&cfg.ScannerSearch), hashStorage, gamesStorage)
	if err != nil {
		return nil, fmt.Errorf("scanner: %w", err)
	}

	services = append(services, scannerService)
	//!!initialize gRPC clients manager
	hubCA := cfg.HubClient.CA
	if hubCA == "" {
		hubCA = cfg.TLS.CertPath
	}

	clientsManagerGRPC := grpcclient.NewGRPCClientManager(log, hubCA, cfg.TLS.KeyPath)

	hubClient, err := clientsManagerGRPC.GetClient("hub", cfg.HubClient.Target, cfg.HubClient.Secure)
	if err != nil {
		return nil, fmt.Errorf("hub connection: %w", err)
	}

	//!Session service
	sessionService, err := newSessionService(log, cfg, scannerService, res)
	if err != nil {
		clientsManagerGRPC.Close()
		return nil, err
	}

	// The station's name at the hub is known once it registers; set below, read per call.
	hubName := func() string { return "" }

	if cfg.Session.MaxSessions > 0 {
		// The players' data follows them between stations through the hub, on a
		// connection of its own: on the commands' and signaling's one, an upload on a busy link
		// held their messages in TCP's queue for minutes, and the hub gave up on the player's
		// return.
		savesConn, savesErr := clientsManagerGRPC.GetClient("hub-saves", cfg.HubClient.Target, cfg.HubClient.Secure)
		if savesErr != nil {
			clientsManagerGRPC.Close()
			return nil, fmt.Errorf("hub connection for players' data: %w", savesErr)
		}

		client := hubsaves.New(savesConn, func() string { return hubName() })

		syncer := saves.NewSyncer(log, client, cfg.Session.UsersDir, savesUploadTimeout)
		sessionService.WithSaves(syncer)
		// A failed session tells the owner why, from a computer the owner cannot look at.
		sessionService.WithReports(hubreports.New(hubClient, func() string { return hubName() }))
	}

	monitoringService.AddCustomCollector(monitoring.CustomMetricPlayerSlots, func() (float32, error) {
		return float32(sessionService.AvailableSlots()), nil
	})

	services = append(services, sessionService)

	//!! initialize main instance
	stationNode := hub.New(log, hubClient, hub.Services{
		MonitoringService: monitoringService,
		ScannerService:    scannerService,
		SessionService:    sessionService,
	}, cfg.Env).WithLocation(link.Locator{Fixed: link.Location{
		Country: cfg.Location.Country, Region: cfg.Location.Region, City: cfg.Location.City,
		Lat: cfg.Location.Lat, Lon: cfg.Location.Lon, Timezone: cfg.Location.Timezone,
	}, LookupURL: cfg.Location.LookupURL})
	hubName = stationNode.HubName
	services = append(services, stationNode)

	//!! initialize debug API server (only in dev/local mode)
	if cfg.DebugAPI.Enabled && (cfg.Env == "local" || cfg.Env == "dev") {
		debugServer := debug.NewDebugServer(
			(*debug.Config)(&cfg.DebugAPI),
			&debug.Dependencies{
				MonitoringService: monitoringService,
				ScannerService:    scannerService,
				SessionService:    sessionService,
			},
			log,
		)

		if debugServer != nil {
			services = append(services, debugServer)

			log.Info("debug API server initialized successfully")
		}
	} else if cfg.DebugAPI.Enabled {
		log.Warn("debug API is enabled but environment is not local/dev, skipping initialization",
			slog.String("env", cfg.Env))
	}

	return &App{
		cfg:       cfg,
		log:       log,
		Services:  services,
		resources: res,
		clients:   clientsManagerGRPC,
	}, nil
}

// savesUploadTimeout bounds one upload of a player's data; a copy is several hundred
// megabytes on a home uplink.
const savesUploadTimeout = 30 * time.Minute

// lastSessionLogsDir sits next to the players' data and outlives it: the logs of the last
// session that ended.
const lastSessionLogsDir = "last-session-logs"

// steamDir sits next to the players' data: the station's Steam client and the copies of it the
// steam mode's sessions run.
const steamDir = "steam"

// shaderCacheDir sits next to the players' data and outlives it: the shaders the station's games
// compiled, for this GPU only.
const shaderCacheDir = "shader-cache"

// mediaDevices returns the GPU nodes and whether the software media driver is selected.
func mediaDevices(cfg *config.Config, drv drivers) (renderNode, cardNode string, softwareMedia bool, err error) {
	softwareMedia = cfg.Session.Drivers.Media == "software"
	if !softwareMedia {
		renderNode = cfg.Session.RenderNode
	}

	if cfg.Session.MaxSessions > 0 {
		cardNode, err = drv.media.cardNode(renderNode)
		if err != nil {
			return "", "", false, fmt.Errorf("the render device's primary node: %w", err)
		}
	}

	return renderNode, cardNode, softwareMedia, nil
}

// newSessionService builds the game session service. With max_sessions set to 0 the
// station reports no slots and the GPU nodes are not looked up.
func newSessionService(
	log *slog.Logger,
	cfg *config.Config,
	games sessions.GameProvider,
	resources sessions.Resources,
) (*sessions.Service, error) {
	drv, err := pickDrivers(*cfg)
	if err != nil {
		return nil, err
	}

	renderNode, cardNode, softwareMedia, err := mediaDevices(cfg, drv)
	if err != nil {
		return nil, err
	}

	// The game runs as its own user; without one, as the station's.
	gameUID, gameGID := 0, 0

	if cfg.Session.MaxSessions > 0 && cfg.Session.GameUser != "" {
		gameUID, gameGID, err = lookupUser(cfg.Session.GameUser)
		if err != nil {
			return nil, fmt.Errorf("game user %s: %w", cfg.Session.GameUser, err)
		}
	}

	dtlsCert, err := loadDTLSCert(cfg.Session.DTLSCert)
	if err != nil {
		return nil, fmt.Errorf("DTLS certificate %s: %w", cfg.Session.DTLSCert, err)
	}

	identity, err := loadIdentityKey(cfg.Session.IdentityKey)
	if err != nil {
		return nil, fmt.Errorf("identity key %s: %w", cfg.Session.IdentityKey, err)
	}

	fecMedia, fecRepair := cfg.Session.Video.FEC()

	streamer := streaming.NewService(log, streaming.Config{
		H264Profile: cfg.Session.Video.Profile,
		// Without the session's socket directory nobody tells the encoder to switch; software
		// sessions encode H.264 only.
		H265:        !softwareMedia && cfg.Session.Video.H265 && cfg.Session.NetworkMode == "none",
		AV1:         !softwareMedia && cfg.Session.Video.AV1 && cfg.Session.NetworkMode == "none",
		FEC:         wrtc.FEC{Media: fecMedia, Repair: fecRepair},
		ICEServers:  cfg.Session.ICEServers,
		PortMin:     cfg.Session.ICEPortMin,
		PortMax:     cfg.Session.ICEPortMax,
		PortGuesses: max(cfg.Session.ICEPortGuesses, 0),
		Certificate: dtlsCert,
		Identity:    identity,
	})

	service := sessions.New(log, sessions.Config{
		ContainerPrefix: cfg.Session.ContainerPrefix,
		MaxSessions:     cfg.Session.MaxSessions,
		Image:           cfg.Session.Image,
		Steam: sessions.SteamConfig{
			Network: cfg.Session.Steam.Network, DNS: cfg.Session.Steam.DNS, Seccomp: cfg.Session.Steam.Seccomp,
		},
		UsersDir:         cfg.Session.UsersDir,
		LogsDir:          filepath.Join(filepath.Dir(cfg.Session.UsersDir), lastSessionLogsDir),
		SteamDir:         filepath.Join(filepath.Dir(cfg.Session.UsersDir), steamDir),
		ShaderCacheDir:   filepath.Join(filepath.Dir(cfg.Session.UsersDir), shaderCacheDir),
		RenderNode:       renderNode,
		CardNode:         cardNode,
		MediaDriver:      cfg.Session.Drivers.Media,
		NetworkMode:      cfg.Session.NetworkMode,
		SocketDir:        cfg.Session.RuntimeSocketDir(),
		RTPHost:          cfg.Session.RTPHost,
		GameUID:          gameUID,
		GameGID:          gameGID,
		PidsLimit:        cfg.Session.PidsLimit,
		Memory:           sessionMemory(cfg.Session.MemoryLimit),
		StopTimeout:      cfg.Session.StopTimeout,
		StartTimeout:     cfg.Session.StartTimeout,
		ReconnectTimeout: cfg.Session.ReconnectTimeout,
		Video:            sessions.VideoConfig(cfg.Session.Video),
		Audio:            sessions.AudioConfig(cfg.Session.Audio),
	}, games, resources, drv.sandbox, streamer).WithDrivers(drv.input.steam(), drv.probes(*cfg)...)

	// The session image may have no encoder on this GPU for a codec the config offers: AV1 on AMD's
	// GPUs before RDNA 3.
	if !softwareMedia {
		service.WithEncoders(streamer.KeepCodecs)
	}

	return service, nil
}

// loadIdentityKey reads the station's identity key, base64 as the installer wrote it; an empty
// path gives nil, no handshake.
func loadIdentityKey(path string) (ed25519.PrivateKey, error) {
	if path == "" {
		return nil, nil
	}

	data, err := os.ReadFile(path) //nolint:gosec // G304: the path is the station's own configuration
	if err != nil {
		return nil, err
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, errors.New("the identity key is damaged")
	}

	return ed25519.PrivateKey(raw), nil
}

// loadDTLSCert reads the station's persistent DTLS certificate; an empty path gives nil, a new
// certificate per connection.
func loadDTLSCert(path string) (*webrtc.Certificate, error) {
	if path == "" {
		return nil, nil //nolint:nilnil // no certificate is configured, not an error
	}

	data, err := os.ReadFile(path) //nolint:gosec // G304: the path is the station's own configuration
	if err != nil {
		return nil, err
	}

	return wrtc.LoadCertificate(string(data))
}

// lookupUser returns the uid and the primary gid of a system user.
func lookupUser(name string) (int, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}

	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return 0, 0, err
	}

	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return 0, 0, err
	}

	return uid, gid, nil
}
