package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/confkit"
)

// Config is auth's configuration, in the order of config/source-auth.example.yaml.
type Config struct {
	Env    string `yaml:"environment"`
	Logger Logger `yaml:"logger"`
	App    App    `yaml:"app"`
	GRPC   GRPC   `yaml:"grpc"`
	// AdminGRPC serves AuthAdmin to the owner's panel only.
	AdminGRPC AdminGRPC `yaml:"admin_grpc"`
	TLS       TLS       `yaml:"tls"`
	Postgres  Postgres  `yaml:"postgres"`
	Redis     Redis     `yaml:"redis"`
	Providers Providers `yaml:"providers"`
	GeoIP     GeoIP     `yaml:"geoip"`
	// AccessTokenTTL and RefreshTokenTTL: how long an access token and a refresh token are valid.
	AccessTokenTTL  time.Duration `yaml:"a_token_ttl"`
	RefreshTokenTTL time.Duration `yaml:"r_token_ttl"`
	Registration    Registration  `yaml:"registration"`
	// LoginLimit refuses an email after too many failed logins.
	LoginLimit LoginLimit `yaml:"login_limit"`
	// Email: the keys emails are stored with, never in the database.
	Email Email `yaml:"email"`
	// Mail sends the emails that confirm an email and reset a password.
	Mail Mail `yaml:"mail"`
}

// Logger configures the service's log.
type Logger struct {
	Level  string `yaml:"level"`
	JSON   bool   `yaml:"json"`
	Source bool   `yaml:"source"`
}

// App names the service in traces and logs and holds the secret of its tokens.
type App struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
	// Secret signs the access tokens of the app seeded by migration 2_add_app. It lives
	// only here, never in the database; changing it rotates the secret.
	Secret string `yaml:"secret"`
}

// GRPC is the listener of the gateway and the hub.
type GRPC struct {
	// Host is the address to listen on; empty means all interfaces. Calls from outside
	// loopback and private networks are rejected either way.
	Host       string `yaml:"host"`
	Port       int    `yaml:"port"`
	TLSEnabled bool   `yaml:"tls_enabled"`
	// Timeout bounds each call.
	Timeout time.Duration `yaml:"timeout"`
}

// AdminGRPC is the listener of the owner's panel: AuthAdmin, on the VPS's loopback, for clients
// with a certificate from the owner's CA (ClientCA) only. Without a port there is none.
type AdminGRPC struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	ClientCA string `yaml:"client_ca"`
}

// TLS is the certificate auth presents and the CA of the services that call it.
type TLS struct {
	CertPath string `yaml:"cert"`
	KeyPath  string `yaml:"key"`
	// CA issues the certificates of the services that call auth (gateway, hub). Set, the main
	// listener takes only them, each to its own methods (api.Callers); empty, any process that
	// reaches the port is served.
	CA string `yaml:"ca"`
}

// Postgres is the connection to auth's database, as auth's own role.
type Postgres struct {
	Host         string        `yaml:"host"`
	Port         string        `yaml:"port"`
	Username     string        `yaml:"username"`
	Password     string        `yaml:"password"`
	Database     string        `yaml:"database"`
	MaxConns     int32         `yaml:"max_conns"`
	MinConns     int32         `yaml:"min_conns"`
	MaxAttempts  int           `yaml:"max_attempts"`
	RetryDelay   time.Duration `yaml:"retry_delay"`
	ConnTimeout  time.Duration `yaml:"conn_timeout"`
	QueryTimeout time.Duration `yaml:"query_timeout"`
	// SSLMode is libpq's sslmode: disable, require, verify-full, ...
	SSLMode string `yaml:"sslmode"`
}

// Redis is the connection to auth's Redis: sessions, OAuth states, TV logins, failed logins.
type Redis struct {
	Host string `yaml:"host"`
	Port string `yaml:"port"`
	// Username is auth's ACL user in its Redis; empty: the default user.
	Username    string        `yaml:"username"`
	Password    string        `yaml:"password"`
	DB          int           `yaml:"db"`
	MaxAttempts int           `yaml:"max_attempts"`
	RetryDelay  time.Duration `yaml:"retry_delay"`
	DialTimeout time.Duration `yaml:"dial_timeout"`
	ReadTimeout time.Duration `yaml:"read_timeout"`
	PoolSize    int           `yaml:"pool_size"`
	// PoolTimeout: how long a call waits for a free connection; zero is read_timeout + 1 s.
	PoolTimeout time.Duration `yaml:"pool_timeout"`
}

// Providers are the outside accounts a player logs in with or links.
type Providers struct {
	// GitHub logs a player in; off unset.
	GitHub Provider `yaml:"github"`
	// Steam links a player's Steam account through Steam's OpenID; off without return_to.
	Steam SteamProvider `yaml:"steam"`
}

// Provider is an OAuth application.
type Provider struct {
	ID       string `yaml:"id"`
	Secret   string `yaml:"secret"`
	Callback string `yaml:"callback"`
}

// SteamProvider is Steam's OpenID: Steam sends the browser back to ReturnTo, the gateway's /auth/steam-callback,
// within Realm, the site's address. OpenID needs no key.
type SteamProvider struct {
	ReturnTo string        `yaml:"return_to"`
	Realm    string        `yaml:"realm"`
	Timeout  time.Duration `yaml:"timeout"`
	// WebAPIKey lets auth take the linked account's avatar; no avatar without it.
	WebAPIKey string `yaml:"web_api_key"`
}

// GitHubEnabled is whether GitHub login is configured. It is optional, the client has none.
func (p Providers) GitHubEnabled() bool {
	return p.GitHub != Provider{}
}

// SteamEnabled is whether players can link their Steam account.
func (p Providers) SteamEnabled() bool {
	return p.Steam.ReturnTo != ""
}

// GeoIP points at a GeoLite2-City database. Empty path: sessions get no city or country.
type GeoIP struct {
	Path string `yaml:"path"`
}

// Registration switches on who may create an account. Both are off by default: an account is
// created only with an invite.
type Registration struct {
	// Open lets anyone register without an invite.
	Open bool `yaml:"open"`
	// OAuthCreatesUsers lets the first OAuth login of an unknown email create its account.
	OAuthCreatesUsers bool `yaml:"oauth_creates_users"`
}

// LoginLimit is the limit of failed logins: an email is refused once it failed Failures times, until Window passes without a
// failure. The count is kept for every email, an account's or not, in Redis. Failures 0: no limit
// (production refuses to start so).
type LoginLimit struct {
	Failures int           `yaml:"failures"`
	Window   time.Duration `yaml:"window"`
}

// Email holds the keys emails are stored with: base64, of 32 bytes. HMACKey finds a user by email, EncKey seals the email itself.
// Losing HMACKey means no one logs in by email; losing EncKey, that emails can no longer be shown.
// Changing either needs the emails sealed again.
type Email struct {
	HMACKey string `yaml:"hmac_key"`
	EncKey  string `yaml:"enc_key"`
}

// Mail is how emails go out: without ResendAPIKey the emails go to the log (development only).
type Mail struct {
	ResendAPIKey string `yaml:"resend_api_key"`
	// From is the sender the emails show, at a domain the mail provider sends for.
	From string `yaml:"from"`
}

// EmailKeys decodes the email keys.
func (c *Config) EmailKeys() (hmacKey, encKey []byte, err error) {
	if hmacKey, err = base64.StdEncoding.DecodeString(c.Email.HMACKey); err != nil || len(hmacKey) != 32 {
		return nil, nil, errors.New("email.hmac_key must be 32 bytes in base64 (openssl rand -base64 32)")
	}

	if encKey, err = base64.StdEncoding.DecodeString(c.Email.EncKey); err != nil || len(encKey) != 32 {
		return nil, nil, errors.New("email.enc_key must be 32 bytes in base64 (openssl rand -base64 32)")
	}

	return hmacKey, encKey, nil
}

// environments auth knows; prod adds the rules of prodIssues.
var environments = []string{"local", "dev", "prod"}

// levels are the log levels the logger section may name.
var levels = []string{"debug", "info", "warn", "error"}

// Default is the configuration a file starts from: what it leaves out keeps these values.
// Booleans default to false, the safe side.
func Default() Config {
	return Config{
		Env:       "prod",
		Logger:    Logger{Level: "info", JSON: true},
		GRPC:      GRPC{Timeout: 20 * time.Second},
		AdminGRPC: AdminGRPC{Host: "127.0.0.1"},
		Postgres: Postgres{
			MaxConns:     10,
			MaxAttempts:  5,
			RetryDelay:   5 * time.Second,
			ConnTimeout:  5 * time.Second,
			QueryTimeout: 5 * time.Second,
			SSLMode:      "disable",
		},
		Redis: Redis{
			MaxAttempts: 5,
			RetryDelay:  5 * time.Second,
			DialTimeout: 5 * time.Second,
			ReadTimeout: 5 * time.Second,
			PoolSize:    10,
		},
		Providers:       Providers{Steam: SteamProvider{Timeout: 10 * time.Second}},
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 31 * 24 * time.Hour,
		LoginLimit:      LoginLimit{Failures: 10, Window: 15 * time.Minute},
	}
}

// Load reads the file at path over Default and validates the result. A key the configuration
// does not know is an error: a typo must not silently leave a default in place.
func Load(path string) (*Config, error) {
	cfg, err := read(path)
	if err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}

	return &cfg, nil
}

// read is Load without the validation.
func read(path string) (Config, error) {
	if path == "" {
		return Config{}, errors.New("no config: pass -config or set CONFIG_PATH")
	}

	data, err := os.ReadFile(path) //nolint:gosec // the config path the operator gave
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	cfg := Default()

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}

	return cfg, nil
}

// Validate reports every problem of the configuration at once.
func (c *Config) Validate() error {
	var errs []error

	check := func(ok bool, msg string) {
		if !ok {
			errs = append(errs, errors.New(msg))
		}
	}

	check(slices.Contains(environments, c.Env), "environment must be one of local, dev, prod")
	check(slices.Contains(levels, c.Logger.Level), "logger level must be one of debug, info, warn, error")

	// The app secret signs access tokens and must come from the deployment's config, never from
	// the repository.
	check(c.App.Secret != "", "app secret is required")

	if _, _, err := c.EmailKeys(); err != nil {
		errs = append(errs, err)
	}

	check(c.AccessTokenTTL > 0, "access token TTL is required")
	check(c.RefreshTokenTTL > 0, "refresh token TTL is required")

	check(c.GRPC.Port != 0, "grpc port is required")
	check(c.GRPC.Timeout > 0, "grpc timeout is required")
	check(c.AdminGRPC.Port == 0 || c.AdminGRPC.ClientCA != "",
		"admin_grpc.client_ca is required: the admin listener takes only the owner's panel")
	check(c.AdminGRPC.Port == 0 || c.AdminGRPC.Port != c.GRPC.Port, "admin_grpc port must differ from grpc port")

	check(c.TLS.CertPath != "", "tls cert path is required")
	check(c.TLS.KeyPath != "", "tls key path is required")
	check(c.TLS.CA == "" || c.GRPC.TLSEnabled, "tls.ca needs grpc.tls_enabled: callers are checked by their certificates")

	check(c.Postgres.Host != "", "postgres host is required")
	check(c.Postgres.Port != "", "postgres port is required")
	check(c.Postgres.Username != "", "postgres username is required")
	check(c.Postgres.Password != "", "postgres password is required")
	check(c.Postgres.Database != "", "postgres database is required")
	check(c.Postgres.MaxAttempts > 0, "postgres max attempts must be greater than 0")

	check(c.Redis.Host != "", "redis host is required")
	check(c.Redis.Port != "", "redis port is required")
	check(c.Redis.DB >= 0, "redis db must be non-negative")

	errs = append(errs, c.Providers.validate()...)

	check(c.Mail.ResendAPIKey == "" || c.Mail.From != "", "mail.from is required with mail.resend_api_key")

	check(c.LoginLimit.Failures >= 0, "login_limit.failures must not be negative")
	check(c.LoginLimit.Failures == 0 || c.LoginLimit.Window > 0, "login_limit.window is required with login_limit.failures")

	if c.Env == "prod" {
		errs = append(errs, c.prodIssues().Err())
	}

	return errors.Join(errs...)
}

// validate: GitHub is set wholly or not at all; Steam returns to an absolute address within its
// realm.
func (p Providers) validate() []error {
	var errs []error

	g := p.GitHub
	if p.GitHubEnabled() && (g.ID == "" || g.Secret == "" || g.Callback == "") {
		errs = append(errs, errors.New("github provider: set id, secret and callback, or none of them"))
	}

	if p.SteamEnabled() {
		returnTo, err := url.Parse(p.Steam.ReturnTo)
		if err != nil || returnTo.Scheme == "" || returnTo.Host == "" || returnTo.RawQuery != "" {
			errs = append(errs, errors.New("steam provider: return_to must be an absolute address without a query"))
		}

		if p.Steam.Realm == "" || !strings.HasPrefix(p.Steam.ReturnTo, strings.TrimSuffix(p.Steam.Realm, "/")) {
			errs = append(errs, errors.New("steam provider: return_to must be within realm"))
		}

		if p.Steam.Timeout <= 0 {
			errs = append(errs, errors.New("steam provider: timeout must be greater than 0"))
		}
	}

	return errs
}

// prodIssues: what must hold for auth in production.
func (c *Config) prodIssues() confkit.ProdIssues {
	var p confkit.ProdIssues
	p.Require(c.GRPC.TLSEnabled, "grpc.tls_enabled is off")
	p.Require(c.TLS.CA != "", "tls.ca is not set: any process that reaches auth's port is served")
	p.Require(!c.Registration.Open, "registration.open lets anyone register")
	p.Require(c.LoginLimit.Failures > 0, "login_limit.failures is 0: a password is guessed with no limit per account")
	p.Require(!c.Registration.OAuthCreatesUsers, "registration.oauth_creates_users lets OAuth create accounts")
	p.Require(c.AdminGRPC.Port != 0, "admin_grpc.port is not set: the owner's panel cannot reach auth")
	p.Secret("app.secret", c.App.Secret, 32)
	p.Secret("postgres.password", c.Postgres.Password, 16)
	p.Require(c.Postgres.Username != "postgres", "postgres.username is the administrator: auth connects as a role of its own (auth-migrate makes it)")
	p.Secret("redis.password", c.Redis.Password, 16)
	p.Require(c.Mail.ResendAPIKey != "", "mail.resend_api_key is empty: no emails go out")

	return p
}

// LogValue is the configuration as the start of the log shows it; it holds no secrets.
func (c *Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("environment", c.Env),
		slog.Group("logger",
			slog.String("level", c.Logger.Level),
			slog.Bool("json", c.Logger.JSON),
			slog.Bool("source", c.Logger.Source),
		),
		slog.Group("app", slog.String("name", c.App.Name), slog.String("version", c.App.Version)),
		slog.Group("grpc",
			slog.String("host", c.GRPC.Host),
			slog.Int("port", c.GRPC.Port),
			slog.Bool("tls_enabled", c.GRPC.TLSEnabled),
			slog.Duration("timeout", c.GRPC.Timeout),
		),
		slog.Group("admin_grpc",
			slog.String("host", c.AdminGRPC.Host),
			slog.Int("port", c.AdminGRPC.Port),
			slog.String("client_ca", c.AdminGRPC.ClientCA),
		),
		slog.Group("tls", slog.String("cert", c.TLS.CertPath), slog.String("key", c.TLS.KeyPath), slog.String("ca", c.TLS.CA)),
		slog.Group("postgres",
			slog.String("host", c.Postgres.Host),
			slog.String("port", c.Postgres.Port),
			slog.String("username", c.Postgres.Username),
			slog.String("database", c.Postgres.Database),
			slog.Int("max_conns", int(c.Postgres.MaxConns)),
			slog.String("sslmode", c.Postgres.SSLMode),
		),
		slog.Group("redis",
			slog.String("host", c.Redis.Host),
			slog.String("port", c.Redis.Port),
			slog.String("username", c.Redis.Username),
			slog.Int("db", c.Redis.DB),
			slog.Int("pool_size", c.Redis.PoolSize),
		),
		slog.Group("providers",
			slog.Bool("github", c.Providers.GitHubEnabled()),
			slog.String("github_callback", c.Providers.GitHub.Callback),
			slog.Bool("steam", c.Providers.SteamEnabled()),
			slog.String("steam_return_to", c.Providers.Steam.ReturnTo),
		),
		slog.Group("geoip", slog.String("path", c.GeoIP.Path)),
		slog.Duration("a_token_ttl", c.AccessTokenTTL),
		slog.Duration("r_token_ttl", c.RefreshTokenTTL),
		slog.Group("registration",
			slog.Bool("open", c.Registration.Open),
			slog.Bool("oauth_creates_users", c.Registration.OAuthCreatesUsers),
		),
		slog.Group("login_limit", slog.Int("failures", c.LoginLimit.Failures), slog.Duration("window", c.LoginLimit.Window)),
		slog.Group("mail", slog.Bool("resend", c.Mail.ResendAPIKey != ""), slog.String("from", c.Mail.From)),
	)
}
