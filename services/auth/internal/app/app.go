package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/geo"
	mailsender "github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/mail"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/postgres"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/steamopenid"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/steamprofile"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/accounts"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/oauth"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/steam"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/transport/grpcapi"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcapp"
	"github.com/markbates/goth"
	"github.com/markbates/goth/providers/github"
	"golang.org/x/sync/errgroup"

	postgreClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/postgre"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
)

// seededAppID is the app migration 2_add_app creates: the browser client.
const seededAppID int32 = 1

// steamAvatarTTL: a Steam avatar is kept as long as the hub keeps the games.
const steamAvatarTTL = time.Hour

// App is auth assembled from its configuration.
type App struct {
	log     *slog.Logger
	servers []*grpcapp.ServerGRPC
	invites *invites.Service
	db      postgreClient.PostgresClient
	cache   redisClient.RedisClient
	cities  *geo.Cities
}

// New assembles auth: it connects to Postgres and Redis (with the retries of their configs) and
// opens the GeoIP database, but listens on nothing yet.
func New(ctx context.Context, log *slog.Logger, cfg *config.Config) (*App, error) {
	emails, err := emailCodec(cfg)
	if err != nil {
		return nil, err
	}

	pgClient, err := postgreClient.New(ctx, (*postgreClient.Config)(&cfg.Postgres))
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}

	rdb, err := redisClient.New(ctx, (*redisClient.Config)(&cfg.Redis))
	if err != nil {
		pgClient.Close()
		return nil, fmt.Errorf("redis: %w", err)
	}

	a := &App{log: log, db: pgClient, cache: rdb, cities: openCities(log, cfg.GeoIP.Path)}

	if err := a.assemble(log, cfg, emails); err != nil {
		a.close()
		return nil, err
	}

	return a, nil
}

// assemble wires the storages and the outside services into the features, and the features into
// the listeners.
func (a *App) assemble(log *slog.Logger, cfg *config.Config, emails *postgres.EmailCodec) error {
	db := postgres.New(a.db, emails)
	cache := redis.New(a.cache)

	// The config signs the tokens of the app seeded by migration 2_add_app; the database holds
	// no secret.
	appSecrets := map[int32]string{seededAppID: cfg.App.Secret}

	logins := sessions.New(log, db, db, appSecrets, cache, cfg.AccessTokenTTL, cfg.RefreshTokenTTL).WithPlaces(a.cities)
	steamLink := steamService(log, cfg, logins, cache, db, a.cache)
	logins.WithAvatars(steamLink)

	mail := mailing.New(log, db, logins, logins).WithMail(db, mailSender(cfg, log))
	logins.ConfirmedOnly(mail.Sends())

	a.invites = invites.New(log, db, logins)

	deps := accounts.Deps{Users: db, Sessions: logins, Notices: mail, Avatars: steamLink, LoginLimit: loginLimit(cfg, a.cache)}
	if !cfg.Registration.Open {
		deps.Invites = a.invites
	}

	main, err := mainServer(log, cfg, grpcapi.New(grpcapi.Deps{
		Accounts: accounts.New(log, deps),
		Sessions: logins,
		Mailing:  mail,
		Invites:  a.invites,
		OAuth:    oauth.New(log, cache, db, logins, steamLink).CreatesUsers(cfg.Registration.OAuthCreatesUsers),
		Steam:    steamLink,
		TV:       tvlogin.New(log, cache, logins, logins, logins),
		Admin:    admin.NewSite(log, logins, db, logins),
	}))
	if err != nil {
		return fmt.Errorf("main listener: %w", err)
	}

	a.servers = append(a.servers, main)

	// The owner's panel has a listener of its own.
	panel, err := adminServer(log, cfg, grpcapi.NewAdmin(admin.New(log, db, cache, a.invites)))
	if err != nil {
		return fmt.Errorf("admin listener: %w", err)
	}

	if panel != nil {
		a.servers = append(a.servers, panel)
	}

	// Without GitHub configured, an OAuth login answers that the provider is not supported.
	if cfg.Providers.GitHubEnabled() {
		gh := cfg.Providers.GitHub
		goth.UseProviders(github.New(gh.ID, gh.Secret, gh.Callback))
	} else {
		log.Info("GitHub login is off: providers.github is not set")
	}

	return nil
}

// steamService lets players link their Steam account to play their own Steam games; nil, off,
// without steam.return_to. The avatar of a linked account needs a Web API key.
func steamService(log *slog.Logger, cfg *config.Config, access steam.Access, states steam.States, store steam.Store, rdb redisClient.RedisClient) *steam.Service {
	if !cfg.Providers.SteamEnabled() {
		return nil
	}

	c := cfg.Providers.Steam
	link := steam.New(log, access, states, store, steamopenid.New(steamopenid.Endpoint, c.Timeout), steam.Config{ReturnTo: c.ReturnTo, Realm: c.Realm})

	if c.WebAPIKey != "" {
		link.WithAvatars(steamprofile.NewCached(steamprofile.New(steamprofile.DefaultBaseURL, c.WebAPIKey, c.Timeout), rdb, steamAvatarTTL))
	}

	return link
}

// openCities opens the GeoIP database. Without one auth works the same; the session list just
// names no places.
func openCities(log *slog.Logger, path string) *geo.Cities {
	if path == "" {
		return nil
	}

	cities, err := geo.Open(path)
	if err != nil {
		log.Warn("GeoIP database not loaded, sessions will have no city or country", slog.String("path", path), slog.Any("error", err))
		return nil
	}

	return cities
}

// Run serves until ctx is done or a listener fails, then stops every listener and closes the
// connections to the databases.
func (a *App) Run(ctx context.Context) error {
	defer a.close()

	a.invites.DeleteExpired(ctx)

	g, ctx := errgroup.WithContext(ctx)
	for _, server := range a.servers {
		g.Go(func() error { return server.Run(ctx) })
	}

	return g.Wait()
}

// close closes the connections to the databases and the GeoIP database.
func (a *App) close() {
	a.db.Close()

	if err := a.cache.Close(); err != nil {
		a.log.Warn("failed to close the Redis connection", slog.Any("error", err))
	}

	if a.cities != nil {
		if err := a.cities.Close(); err != nil {
			a.log.Warn("failed to close the GeoIP database", slog.Any("error", err))
		}
	}
}

// mainServer is the listener of the gateway and the hub, on private networks only. With tls.ca
// it takes only their certificates, each to its own methods (grpcapi.Callers).
func mainServer(log *slog.Logger, cfg *config.Config, authAPI grpcapp.ApiGRPC) (*grpcapp.ServerGRPC, error) {
	var server *grpcapp.ServerGRPC

	if cfg.TLS.CA == "" {
		log.Warn("tls.ca is not set: auth serves any process that reaches its port")

		server = grpcapp.New(log, cfg.GRPC.Port, cfg.GRPC.TLSEnabled, cfg.GRPC.Timeout, cfg.TLS.CertPath, cfg.TLS.KeyPath, authAPI)
	} else {
		var err error

		server, err = grpcapp.NewMutualTLS(log, cfg.GRPC.Port, cfg.GRPC.Timeout, cfg.TLS.CertPath, cfg.TLS.KeyPath, cfg.TLS.CA, authAPI)
		if err != nil {
			return nil, err
		}

		server.AllowCallers(grpcapi.Callers())
	}

	server.ListenOn(cfg.GRPC.Host).PrivateNetworkOnly()

	if cfg.Env == "local" || cfg.Env == "dev" {
		server.WithReflection()
	}

	return server, nil
}

// adminServer is the owner's panel's listener: AuthAdmin on the VPS's loopback, for clients
// with a certificate from the owner's CA only. Without a port there is none.
func adminServer(log *slog.Logger, cfg *config.Config, panel grpcapp.ApiGRPC) (*grpcapp.ServerGRPC, error) {
	if cfg.AdminGRPC.Port == 0 {
		return nil, nil
	}

	server, err := grpcapp.NewMutualTLS(log, cfg.AdminGRPC.Port, cfg.GRPC.Timeout, cfg.TLS.CertPath, cfg.TLS.KeyPath, cfg.AdminGRPC.ClientCA, panel)
	if err != nil {
		return nil, err
	}

	return server.ListenOn(cfg.AdminGRPC.Host).PrivateNetworkOnly(), nil
}

// loginLimit counts failed logins in Redis, keyed by an HMAC of the email with the key emails are
// looked up by; nil without login_limit.failures.
func loginLimit(cfg *config.Config, rdb redisClient.RedisClient) accounts.LoginLimiter {
	if cfg.LoginLimit.Failures == 0 {
		return nil
	}

	hmacKey, _, _ := cfg.EmailKeys() // the config's validation decoded the keys already

	return redis.NewLoginLimit(rdb, hmacKey, cfg.LoginLimit.Failures, cfg.LoginLimit.Window)
}

// emailCodec is how the storage keeps emails: sealed with the keys of the config.
func emailCodec(cfg *config.Config) (*postgres.EmailCodec, error) {
	hmacKey, encKey, err := cfg.EmailKeys()
	if err != nil {
		return nil, err
	}

	return postgres.NewEmailCodec(hmacKey, encKey)
}

// mailSender sends over Resend, or into the log without a key: production refuses to start
// without one.
func mailSender(cfg *config.Config, log *slog.Logger) mailing.Sender {
	if cfg.Mail.ResendAPIKey == "" {
		log.Warn("mail.resend_api_key is empty: emails go to the log")
		return mailsender.NewLog(log)
	}

	return mailsender.NewResend(cfg.Mail.ResendAPIKey, cfg.Mail.From, &http.Client{Timeout: 10 * time.Second})
}
