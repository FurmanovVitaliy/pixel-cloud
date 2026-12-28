package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/imagecheck"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/geoip"
	hubredis "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/enroll"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/playerkeys"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/reports"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stats"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/touchlayouts"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/transport/grpcapi"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	igdbClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/igdb"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcapp"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcclient"
	authAdapter "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/auth"
	igdbAdapter "github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/igdb"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/steamapi"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/steamgriddb"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/steamigdb"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/adapters/steamstore"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
)

// App is the hub assembled from its configuration.
type App struct {
	log      *slog.Logger
	cache    redisClient.RedisClient
	play     *play.Service
	stations *stations.Lifecycle
	// library is dropped at the start when no other hub instance has live stations.
	library *library.Service
	// stationServer serves the stations, gatewayServer the gateway, adminServer the owner's
	// panel (nil without admin_grpc.port).
	stationServer *grpcapp.ServerGRPC
	gatewayServer *grpcapp.ServerGRPC
	adminServer   *grpcapp.ServerGRPC
}

// withGameCatalog gives the library IGDB: it only names and describes games, and without it
// the hub keeps the stations' names. The catalog is returned for the Steam cards;
// nil when IGDB is not configured or unavailable.
func withGameCatalog(ctx context.Context, log *slog.Logger, lib *library.Service, cfg *config.Config, sgd *steamgriddb.Client) *igdbAdapter.Catalog {
	if cfg.IGDB.ClientID == "" || cfg.IGDB.APIToken == "" {
		log.WarnContext(ctx, "IGDB is not configured, new games keep the stations' names")
		return nil
	}

	client, newErr := igdbClient.New(ctx, &igdbClient.Config{ClientID: cfg.IGDB.ClientID, APIToken: cfg.IGDB.APIToken, QueryTimeout: cfg.IGDB.QueryTimeout})
	if newErr != nil {
		log.WarnContext(ctx, "IGDB is unavailable, new games keep the stations' names until restart", slog.Any("error", newErr))
		return nil
	}

	catalog := igdbAdapter.NewCatalog(log, client, igdbAdapter.Limits{
		Screenshots: cfg.IGDB.MaxScreenshots,
		Artworks:    cfg.IGDB.MaxArtworks,
		Videos:      cfg.IGDB.MaxVideos,
	})

	var gameCatalog library.GameCatalog = catalog
	if sgd != nil {
		gameCatalog = steamgriddb.GameCatalog{Next: gameCatalog, Client: sgd, Log: log}
	}

	lib.WithCatalog(imagecheck.GameCatalog{Next: gameCatalog, Checker: imagecheck.New(log)})

	return catalog
}

// New assembles the hub: it connects to Redis (with the retries of its config) and opens its
// directories and the GeoIP database, but listens on nothing yet.
func New(ctx context.Context, log *slog.Logger, cfg *config.Config) (*App, error) {
	rdb, err := redisClient.New(ctx, (*redisClient.Config)(&cfg.Redis))
	if err != nil {
		return nil, fmt.Errorf("redis: %w", err)
	}

	a := &App{log: log, cache: rdb}
	if err := a.assemble(ctx, log, cfg); err != nil {
		a.close()
		return nil, err
	}

	return a, nil
}

// commandTimeout and commandRetries are what a command to a station gets when it does not
// set its own; the commands of a play session set theirs.
const (
	commandTimeout = 30 * time.Second
	commandRetries = 3
)

// signalingSessionWait is how long a play session waits for its player: not less than the
// station's reconnect_timeout.
const signalingSessionWait = 5 * time.Minute

// assemble wires the storages and the outside services into the domain services and listeners.
func (a *App) assemble(ctx context.Context, log *slog.Logger, cfg *config.Config) error {
	rdb := a.cache
	identityGenerator := stations.NewIdentityGenerator()
	instanceID := identityGenerator.GenerateID()

	a.library = library.NewService(log, hubredis.NewLibraryStorage(rdb)).WithLinks(hubredis.NewLibraryLinksStore(rdb))
	metadataService := stations.NewMetadataService(log, hubredis.NewStationStorage(rdb))
	commandBus := hubredis.NewCommandBus(log, rdb)
	commandService := stations.NewCommandService(log, identityGenerator, commandTimeout, commandRetries).WithCommandBus(commandBus)
	signalingBus := hubredis.NewSignalingBus(log, rdb)
	signalingService := stations.NewSignalingService(log, signalingSessionWait).WithSignalingBus(signalingBus)
	stationRegistry := hubredis.NewStationRegistry(rdb, stationLeaseTTL)

	a.stations = stations.NewLifecycle(log, instanceID, metadataService, commandService, signalingService, a.library, identityGenerator).
		WithRegistry(stationRegistry)

	// The hub asks auth who a player is.
	authConn, err := authClient(log, cfg)
	if err != nil {
		return fmt.Errorf("auth client: %w", err)
	}

	players := authAdapter.NewVerifier(authAdapter.WithTimeout(sso.NewAuthClient(authConn), cfg.Auth.Timeout))

	// Stations come from the account pages and wait for the owner.
	enrolled := enroll.New(rdb)
	playerStats := stats.New(rdb)
	sessionStore := hubredis.NewPlaySessionStore(rdb)
	sessionRouter := hubredis.NewPlaySessionRouter(sessionStore, signalingBus, signalingSessionWait, func(closed stations.ClosedSession) {
		play.RecordClosedSession(log, playerStats, closed)
	})

	grants := saves.NewGrantsWithStore(hubredis.NewSavesGrantsStore(rdb))

	playService := play.NewService(log, a.library, metadataService, commandService, a.stations, sessionRouter, identityGenerator, players, grants).
		WithMode(play.Mode(cfg.Mode)).
		WithLocker(hubredis.NewDistributedLock(rdb)).
		WithPlayLimit(hubredis.NewLimit(rdb, "plays", cfg.Limits.PlaysPerMinute, time.Minute)).
		WithStationCerts(enrolled.CertAt).
		WithStats(playerStats, enrolled.OwnerAt)
	a.play = playService

	a.stations.OnSessionEnded(playService.EndSessionFromStation)
	a.stations.OnStationUnregistered(func(c context.Context, stationID string) {
		_ = sessionRouter.CloseStationSessions(c, stationID)
	})

	var sgd *steamgriddb.Client
	if cfg.SteamGridDB.APIKey != "" {
		sgd = steamgriddb.New(steamgriddb.DefaultBaseURL, cfg.SteamGridDB.APIKey, cfg.SteamGridDB.Timeout)
	}

	igdbCatalog := withGameCatalog(ctx, log, a.library, cfg, sgd)

	if cfg.Mode == config.ModeSteam {
		// The store describes Steam games; IGDB, when it is there, fills their cards in.
		var steamCatalog library.SteamCatalog = steamstore.NewCatalog(steamstore.DefaultBaseURL, cfg.Steam.StoreLanguage, cfg.Steam.Timeout)
		if igdbCatalog != nil {
			steamCatalog = steamigdb.NewCatalog(log, steamCatalog, igdbCatalog)
		}

		if sgd != nil {
			steamCatalog = steamgriddb.SteamCatalog{Next: steamCatalog, Client: sgd, Log: log}
		}

		// A shot of low resolution or of one color never reaches a card.
		steamCatalog = imagecheck.SteamCatalog{Next: steamCatalog, Checker: imagecheck.New(log)}

		a.library.WithSteamCatalog(steamCatalog)

		steamClient := steamapi.New(steamapi.DefaultBaseURL, cfg.Steam.WebAPIKey, cfg.Steam.Timeout)
		playService.WithSteamLibraries(steam.NewLibraries(steamClient, rdb, cfg.Steam.OwnedTTL)).
			WithSteamAchievements(steamClient)
	}

	gameLibraryAPI := grpcapi.NewHubAPI(playService, a.library)

	savesStore, err := saves.NewStore(cfg.Saves.Dir, cfg.Saves.MaxBytes)
	if err != nil {
		return fmt.Errorf("the saves directory %s: %w", cfg.Saves.Dir, err)
	}

	savesStore.KeepVersions(cfg.Saves.KeepVersions)

	// Without its directory the hub runs on and refuses the stations' reports of failed sessions.
	reportStore, err := reports.NewStore(cfg.Reports.Dir, cfg.Reports.Keep)
	if err != nil {
		log.WarnContext(ctx, "failed to open the reports directory, failed sessions are not reported",
			slog.String("dir", cfg.Reports.Dir), slog.Any("error", err))

		reportStore = nil
	}
	// The player's devices and the wraps of their next upload.
	playerKeys := playerkeys.New(rdb)
	// Without its directory the hub runs on and keeps no touch layouts: the browsers keep their own.
	touchStore, err := touchlayouts.NewStore(cfg.Saves.Dir)
	if err != nil { //coverage:ignore the saves directory was just created
		log.WarnContext(ctx, "failed to open the touch layouts directory, touch layouts are not kept",
			slog.String("dir", cfg.Saves.Dir), slog.Any("error", err))

		touchStore = nil
	}

	stationAPI := grpcapi.NewHubStationAPI(a.stations, playService, savesStore).WithBanned(enrolled.BannedAt).WithPlayerKeys(playerKeys).
		WithReports(reportStore)

	signalingAPI := grpcapi.NewHubSignalingAPI(playService, openPlaces(ctx, log, cfg.GeoIP.Path), ice.Config{
		StunURLs:   cfg.ICE.StunURLs,
		TurnURLs:   cfg.ICE.TurnURLs,
		TurnSecret: cfg.ICE.TurnSecret,
		TurnTTL:    cfg.ICE.TurnTTL,
	}).WithPlayerKeys(playerKeys, savesStore).
		// The recovery file resets a password against the player's keys.
		WithRecovery(authAdapter.NewRecoveryAccounts(authAdapter.WithTimeout(sso.NewAuthClient(authConn), cfg.Auth.Timeout))).
		WithKeyLimit(hubredis.NewLimit(rdb, "key_changes", cfg.Limits.KeyChangesPerHour, time.Hour)).
		WithTouchLayouts(touchStore)

	a.stationServer, a.gatewayServer, err = servers(log, cfg, stationAPI, gameLibraryAPI, signalingAPI, grpcapi.NewHubEnrollAPI(playService, enrolled))
	if err != nil {
		return fmt.Errorf("the gRPC listeners: %w", err)
	}

	a.adminServer, err = adminServer(log, cfg, grpcapi.NewHubAdminAPI(playService, a.stations, savesStore, enrolled, reportStore))
	if err != nil {
		return fmt.Errorf("the admin listener: %w", err)
	}

	return nil
}

// openPlaces opens the GeoIP database; without one (nil, which places nobody) stations are
// picked by load alone.
func openPlaces(ctx context.Context, log *slog.Logger, path string) *geoip.Locator {
	places, err := geoip.Open(path)
	if err != nil {
		log.WarnContext(ctx, "GeoIP database not loaded, stations are picked by load only", slog.String("path", path), slog.Any("error", err))
		return nil
	}

	return places
}

// Run clears what the previous process left, then serves until ctx is done or a listener fails,
// and closes the connection to Redis.
func (a *App) Run(ctx context.Context) error {
	defer a.close()

	// Drop the previous process's library only when no other hub instance currently owns live
	// stations; otherwise a joining hub instance would wipe the active catalog.
	if !a.stations.HasLiveStations(ctx) {
		dropped, err := a.library.DropAll(ctx)
		if err != nil {
			return fmt.Errorf("drop the previous process's library: %w", err)
		}

		if dropped > 0 {
			a.log.InfoContext(ctx, "the previous process's library is dropped", slog.Int("games", dropped))
		}
	}

	// Stations recorded by a previous process without a live hub owner are removed.
	if err := a.stations.DropStaleStations(ctx); err != nil {
		a.log.ErrorContext(ctx, "failed to remove stale stations", slog.Any("error", err))
	}

	g, ctx := errgroup.WithContext(ctx)
	// A block or a revoked login ends the player's game within loginCheckInterval.
	g.Go(func() error { a.play.WatchLogins(ctx, loginCheckInterval); return nil })
	// A station whose clean-up failed when it left goes within two sweeps.
	g.Go(func() error { a.stations.WatchLostStations(ctx, lostStationsInterval); return nil })
	// Keep ownership leases alive in Redis for stations connected to this hub instance.
	g.Go(func() error { a.stations.WatchLeases(ctx, leaseRenewInterval); return nil })

	for _, server := range []*grpcapp.ServerGRPC{a.stationServer, a.gatewayServer, a.adminServer} {
		if server != nil {
			g.Go(func() error { return server.Run(ctx) })
		}
	}

	return g.Wait()
}

// close closes the connection to Redis.
func (a *App) close() {
	if err := a.cache.Close(); err != nil && !errors.Is(err, context.Canceled) {
		a.log.Warn("failed to close the Redis connection", slog.Any("error", err))
	}
}

// authClient is the connection to auth. With tls.ca the hub presents its certificate and checks
// auth's by the CA; without, it trusts auth's certificate when it is its own.
func authClient(log *slog.Logger, cfg *config.Config) (*grpc.ClientConn, error) {
	clients := grpcclient.NewGRPCClientManager(log, cfg.TLS.Cert, cfg.TLS.Key)

	if cfg.TLS.CA != "" {
		var err error

		if clients, err = clients.WithIdentity(cfg.TLS.Cert, cfg.TLS.Key, cfg.TLS.CA); err != nil {
			return nil, err
		}
	}

	return clients.GetClient("auth", cfg.Auth.Address, cfg.Auth.Secure)
}

// servers splits the hub's API by caller: the stations reach only StationNodeHub on
// grpc, the gateway reaches the rest on gateway_grpc. Both refuse callers outside loopback and
// private networks: the stations call through WireGuard.
func servers(log *slog.Logger, cfg *config.Config, station grpcapp.ApiGRPC, gateway ...grpcapp.ApiGRPC) (stationServer, gatewayServer *grpcapp.ServerGRPC, err error) {
	stationServer = grpcapp.New(log, cfg.GRPC.Port, cfg.GRPC.TLSEnabled, cfg.GRPC.Timeout, cfg.TLS.Cert, cfg.TLS.Key, station).
		ListenOn(cfg.GRPC.Host).
		PrivateNetworkOnly()

	// With tls.ca the gateway's listener takes only the gateway's certificate.
	if cfg.TLS.CA == "" {
		gatewayServer = grpcapp.New(log, cfg.GatewayGRPC.Port, cfg.GRPC.TLSEnabled, cfg.GRPC.Timeout, cfg.TLS.Cert, cfg.TLS.Key, gateway...)
	} else {
		gatewayServer, err = grpcapp.NewMutualTLS(log, cfg.GatewayGRPC.Port, cfg.GRPC.Timeout, cfg.TLS.Cert, cfg.TLS.Key, cfg.TLS.CA, gateway...)
		if err != nil {
			return nil, nil, err
		}

		gatewayServer.AllowCallers(grpcapi.GatewayCallers())
	}

	gatewayServer.ListenOn(cfg.GatewayGRPC.Host).PrivateNetworkOnly()

	if cfg.Env == "local" || cfg.Env == "dev" {
		stationServer.WithReflection()
		gatewayServer.WithReflection()
	}

	return stationServer, gatewayServer, nil
}

// adminServer is the owner's panel's listener: HubAdmin on the VPS's loopback, for clients
// with a certificate from the owner's CA only. Without a port there is none.
func adminServer(log *slog.Logger, cfg *config.Config, admin grpcapp.ApiGRPC) (*grpcapp.ServerGRPC, error) {
	if cfg.AdminGRPC.Port == 0 {
		return nil, nil
	}

	server, err := grpcapp.NewMutualTLS(log, cfg.AdminGRPC.Port, cfg.GRPC.Timeout, cfg.TLS.Cert, cfg.TLS.Key, cfg.AdminGRPC.ClientCA, admin)
	if err != nil {
		return nil, err
	}

	return server.ListenOn(cfg.AdminGRPC.Host).PrivateNetworkOnly(), nil
}

// loginCheckInterval is how often the hub asks auth whether the players playing are still
// logged in and not blocked.
const loginCheckInterval = 30 * time.Second

// lostStationsInterval is how often the hub looks for stations Redis keeps but no hub owns.
const lostStationsInterval = 5 * time.Minute

// stationLeaseTTL and leaseRenewInterval control how long a hub instance's ownership lease for
// a connected station lives in Redis and how often it is refreshed.
const (
	stationLeaseTTL    = 30 * time.Second
	leaseRenewInterval = 10 * time.Second
)
