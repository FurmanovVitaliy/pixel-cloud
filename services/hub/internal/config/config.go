package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/confkit"
)

// Config is the hub's configuration, in the order of config/source-hub.example.yaml.
type Config struct {
	App    App    `yaml:"app"`
	Env    string `yaml:"environment"`
	Logger Logger `yaml:"logger"`
	GRPC   GRPC   `yaml:"grpc"`
	// GatewayGRPC serves the gateway apart from the stations.
	GatewayGRPC GatewayGRPC `yaml:"gateway_grpc"`
	// AdminGRPC serves HubAdmin to the owner's panel only.
	AdminGRPC AdminGRPC `yaml:"admin_grpc"`
	TLS       TLS       `yaml:"tls"`
	Redis     Redis     `yaml:"redis"`
	// Auth is the auth service the hub asks who a player is.
	Auth AuthClient `yaml:"auth_client"`
	// Library is retired: the library is for logged-in players only. A
	// config written before still has the section; the hub passes it over (Retired).
	Library *RetiredLibrary `yaml:"library"`
	// Demo is retired: the guest showcase is a service of its own (services/demo). A hub that
	// served it kept its settings here; the hub passes the section over (Retired).
	Demo map[string]any `yaml:"demo"`
	// GeoIP places players on the map to pick the nearest station.
	GeoIP GeoIP `yaml:"geoip"`
	// Saves: where the hub keeps a copy of each player's data.
	Saves Saves `yaml:"saves"`
	// Reports: where the hub keeps the stations' reports of failed sessions.
	Reports Reports `yaml:"reports"`
	// IGDB names and describes the games stations bring; without id and token the
	// games keep the stations' names and go without a poster or description.
	IGDB IGDB `yaml:"igdb"`
	// ICE: what a player's browser makes its connection to a station through.
	ICE ICE `yaml:"ice"`
	// Mode is the one mode of the whole system, circle or steam; the owner chooses it here
	// and every station runs in it.
	Mode string `yaml:"mode"`
	// Steam: what the steam mode asks the Steam store and Web API.
	Steam Steam `yaml:"steam"`
	// SteamGridDB: optional transparent game title logos; empty api_key skips it.
	SteamGridDB SteamGridDB `yaml:"steamgriddb"`
	// Limits bound what one account may ask of the hub; the gateway bounds each address.
	Limits Limits `yaml:"limits"`
}

// Limits are the calls one player account may make, counted in Redis by every copy of the hub.
type Limits struct {
	// PlaysPerMinute bounds POST /play: each starts or finds a session on a station.
	PlaysPerMinute int `yaml:"plays_per_minute"`
	// KeyChangesPerHour bounds the changes of the player's keys: devices added and removed, the
	// wraps of the next upload and the Steam sign-in.
	KeyChangesPerHour int `yaml:"key_changes_per_hour"`
}

// App names the service in traces and logs.
type App struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
}

// Logger configures the service's log.
type Logger struct {
	Level  string `yaml:"level"`
	JSON   bool   `yaml:"json"`
	Source bool   `yaml:"source"`
}

// GRPC is the listener of the stations: it serves only StationNodeHub. Its TLS and call timeout
// are those of every listener.
type GRPC struct {
	// Host is the address to listen on; empty means all interfaces. In a deployment it is
	// the WireGuard address of the VPS. Calls from outside loopback and private
	// networks are rejected either way.
	Host       string        `yaml:"host"`
	Port       int           `yaml:"port"`
	TLSEnabled bool          `yaml:"tls_enabled"`
	Timeout    time.Duration `yaml:"timeout"`
}

// GatewayGRPC is the listener of the gateway: GatewayHub, GameLibrary and StationEnrollment. A
// station calling them could pose as the gateway and set its grpcgateway-* headers, so it
// listens on loopback unless the config says otherwise.
type GatewayGRPC struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

// AdminGRPC is the listener of the owner's panel: HubAdmin, on the VPS's loopback, for clients
// with a certificate from the owner's CA (ClientCA) only. Without a port there is none.
type AdminGRPC struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	ClientCA string `yaml:"client_ca"`
}

// TLS names the hub's certificate and the CA of the services'.
type TLS struct {
	// Cert is the hub's certificate: the server's on every listener and, with CA, the client's
	// to auth (URI SAN spiffe://pixelcloud/hub).
	Cert string `yaml:"cert"`
	Key  string `yaml:"key"`
	// CA issues the services' certificates. Set, gateway_grpc takes only the gateway's and the hub
	// presents Cert to auth and checks auth by it; the stations' listener is not affected.
	CA string `yaml:"ca"`
}

// Redis is the hub's own Redis.
type Redis struct {
	Host string `yaml:"host"`
	Port string `yaml:"port"`
	// Username is the hub's ACL user in its Redis; empty: the default user.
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

// AuthClient is the connection to auth.
type AuthClient struct {
	Address string        `yaml:"address"`
	Secure  bool          `yaml:"secure"`
	Timeout time.Duration `yaml:"timeout"`
}

// RetiredLibrary is the retired library section, read only to be passed over.
type RetiredLibrary struct {
	Public bool `yaml:"public"`
}

// Retired names the retired keys the config still has: the hub runs without them.
func (c *Config) Retired() []string {
	var out []string
	if c.Library != nil {
		out = append(out, "library.public")
	}

	if c.Demo != nil {
		out = append(out, "demo")
	}

	return out
}

// GeoIP is a MaxMind-format city database; without it stations are picked by load.
type GeoIP struct {
	Path string `yaml:"path"`
}

// Saves keeps the last KeepVersions copies of each player in Dir, each refused above MaxBytes.
type Saves struct {
	Dir          string `yaml:"dir"`
	MaxBytes     int64  `yaml:"max_bytes"`
	KeepVersions int    `yaml:"keep_versions"`
}

// Reports keeps the stations' reports of failed sessions, the newest Keep of each station.
type Reports struct {
	Dir  string `yaml:"dir"`
	Keep int    `yaml:"keep"`
}

// IGDB is a Twitch application (client id) and its app access token.
type IGDB struct {
	ClientID       string        `yaml:"id"`
	APIToken       string        `yaml:"token"`
	QueryTimeout   time.Duration `yaml:"query_timeout"`
	MaxScreenshots int           `yaml:"max_screenshots"`
	MaxArtworks    int           `yaml:"max_artworks"`
	MaxVideos      int           `yaml:"max_videos"`
}

// ICE is the STUN servers and the VPS's relay. Without turn_urls the browser gets only STUN and
// reaches a station only where a direct path exists.
type ICE struct {
	StunURLs []string `yaml:"stun_urls"`
	TurnURLs []string `yaml:"turn_urls"`
	// TurnSecret is the relay's static-auth-secret.
	TurnSecret string        `yaml:"turn_secret"`
	TurnTTL    time.Duration `yaml:"turn_ttl"`
}

// Steam is what the steam mode asks: the Steam store describes games in StoreLanguage; the Web API key tells which games a
// player owns.
type Steam struct {
	WebAPIKey     string        `yaml:"web_api_key"`
	StoreLanguage string        `yaml:"store_language"`
	Timeout       time.Duration `yaml:"timeout"`
	// OwnedTTL: how long the hub keeps a player's owned games before asking Steam again.
	OwnedTTL time.Duration `yaml:"owned_ttl"`
}

// SteamGridDB fetches transparent game title logos when APIKey is configured.
type SteamGridDB struct {
	APIKey  string        `yaml:"api_key"`
	Timeout time.Duration `yaml:"timeout"`
}

// The modes of the system.
const (
	ModeCircle = "circle"
	ModeSteam  = "steam"
)

// environments the hub knows; prod adds the rules of prodIssues.
var environments = []string{"local", "dev", "prod"}

// levels are the log levels the logger section may name.
var levels = []string{"debug", "info", "warn", "error"}

// Default is the configuration a file starts from: what it leaves out keeps these values.
func Default() Config {
	return Config{
		Env:         "prod",
		Logger:      Logger{Level: "info", JSON: true},
		GatewayGRPC: GatewayGRPC{Host: "127.0.0.1"},
		AdminGRPC:   AdminGRPC{Host: "127.0.0.1"},
		Auth:        AuthClient{Address: "localhost:44044", Secure: true, Timeout: 5 * time.Second},
		GeoIP:       GeoIP{Path: "./services/hub/opt/GeoLite2-City.mmdb"},
		Saves:       Saves{Dir: "./data/saves", MaxBytes: 2 << 30, KeepVersions: 5},
		Reports:     Reports{Dir: "./data/reports", Keep: 50},
		IGDB:        IGDB{QueryTimeout: 10 * time.Second, MaxScreenshots: 5, MaxArtworks: 5, MaxVideos: 5},
		ICE:         ICE{StunURLs: []string{"stun:stun.l.google.com:19302"}, TurnTTL: 24 * time.Hour},
		Mode:        ModeCircle,
		Steam:       Steam{StoreLanguage: "english", Timeout: 10 * time.Second, OwnedTTL: time.Hour},
		SteamGridDB: SteamGridDB{Timeout: 10 * time.Second},
		Limits:      Limits{PlaysPerMinute: 20, KeyChangesPerHour: 60},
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

	check(c.App.Name != "", "app name is required")
	check(c.App.Version != "", "app version is required")
	check(slices.Contains(environments, c.Env), "environment must be one of local, dev, prod")
	check(slices.Contains(levels, c.Logger.Level), "logger level must be one of debug, info, warn, error")

	check(c.GRPC.Port > 0, "grpc port is required")
	check(c.GRPC.Timeout > 0, "grpc timeout is required")
	check(c.GatewayGRPC.Port > 0, "gateway_grpc port is required")
	check(c.GatewayGRPC.Port != c.GRPC.Port, "gateway_grpc port must differ from the stations' grpc port")

	if c.AdminGRPC.Port != 0 {
		check(c.AdminGRPC.ClientCA != "", "admin_grpc.client_ca is required: the admin listener takes only the owner's panel")
		check(c.AdminGRPC.Port != c.GRPC.Port && c.AdminGRPC.Port != c.GatewayGRPC.Port, "admin_grpc port must differ from the other listeners' ports")
	}

	check(c.TLS.Cert != "", "tls cert path is required")
	check(c.TLS.Key != "", "tls key path is required")
	check(c.TLS.CA == "" || (c.GRPC.TLSEnabled && c.Auth.Secure), "tls.ca needs grpc.tls_enabled and auth_client.secure: services are checked by their certificates")

	check(c.Redis.Host != "", "redis host is required")
	check(c.Redis.Port != "", "redis port is required")
	check(c.Redis.DB >= 0, "redis db must be non-negative")

	check(c.Auth.Address != "", "auth_client.address is required")
	check(c.Auth.Timeout > 0, "auth_client.timeout must be greater than 0")

	check(c.Saves.Dir != "", "saves.dir is required")
	check(c.Saves.MaxBytes > 0, "saves.max_bytes must be greater than 0")
	check(c.Saves.KeepVersions > 0, "saves.keep_versions must be greater than 0")
	check(c.Reports.Keep > 0, "reports.keep must be greater than 0")

	check(c.Limits.PlaysPerMinute > 0 && c.Limits.KeyChangesPerHour > 0, "limits: plays_per_minute and key_changes_per_hour must be greater than 0")
	check(len(c.ICE.TurnURLs) == 0 || c.ICE.TurnSecret != "", "ice.turn_secret is required with ice.turn_urls: the relay takes no one without a password")

	switch c.Mode {
	case ModeCircle:
	case ModeSteam:
		check(c.Steam.WebAPIKey != "", "steam.web_api_key is required in the steam mode: without it the hub cannot tell which games a player owns")
	default:
		check(false, "mode must be circle or steam")
	}

	if c.Env == "prod" {
		errs = append(errs, c.prodIssues().Err())
	}

	return errors.Join(errs...)
}

// prodIssues: what must hold for the hub in production.
func (c *Config) prodIssues() confkit.ProdIssues {
	var p confkit.ProdIssues
	p.Require(c.GRPC.TLSEnabled, "grpc.tls_enabled is off")
	p.Require(c.Auth.Secure, "auth_client.secure is off")
	p.Require(c.TLS.CA != "", "tls.ca is not set: gateway_grpc serves any process that reaches it, and auth refuses the hub")
	p.Require(c.AdminGRPC.Port != 0, "admin_grpc.port is not set: the owner's panel cannot reach the hub")
	p.Secret("redis.password", c.Redis.Password, 16)

	if len(c.ICE.TurnURLs) > 0 {
		p.Secret("ice.turn_secret", c.ICE.TurnSecret, 32)
	}

	if c.Mode == ModeSteam {
		p.Secret("steam.web_api_key", c.Steam.WebAPIKey, 32)
	}

	return p
}

// LogValue is the configuration as the start of the log shows it; it holds no secrets.
func (c *Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("environment", c.Env),
		slog.Group("app", slog.String("name", c.App.Name), slog.String("version", c.App.Version)),
		slog.Group("logger",
			slog.String("level", c.Logger.Level),
			slog.Bool("json", c.Logger.JSON),
			slog.Bool("source", c.Logger.Source),
		),
		slog.Group("grpc",
			slog.String("host", c.GRPC.Host),
			slog.Int("port", c.GRPC.Port),
			slog.Bool("tls_enabled", c.GRPC.TLSEnabled),
			slog.Duration("timeout", c.GRPC.Timeout),
		),
		slog.Group("gateway_grpc", slog.String("host", c.GatewayGRPC.Host), slog.Int("port", c.GatewayGRPC.Port)),
		slog.Group("admin_grpc",
			slog.String("host", c.AdminGRPC.Host),
			slog.Int("port", c.AdminGRPC.Port),
			slog.String("client_ca", c.AdminGRPC.ClientCA),
		),
		slog.Group("tls", slog.String("cert", c.TLS.Cert), slog.String("key", c.TLS.Key), slog.String("ca", c.TLS.CA)),
		slog.Group("redis",
			slog.String("host", c.Redis.Host),
			slog.String("port", c.Redis.Port),
			slog.String("username", c.Redis.Username),
			slog.Int("db", c.Redis.DB),
			slog.Int("pool_size", c.Redis.PoolSize),
		),
		slog.Group("auth_client",
			slog.String("address", c.Auth.Address),
			slog.Bool("secure", c.Auth.Secure),
			slog.Duration("timeout", c.Auth.Timeout),
		),
		slog.String("geoip", c.GeoIP.Path),
		slog.Group("saves", slog.String("dir", c.Saves.Dir), slog.Int64("max_bytes", c.Saves.MaxBytes), slog.Int("keep_versions", c.Saves.KeepVersions)),
		slog.Group("reports", slog.String("dir", c.Reports.Dir), slog.Int("keep", c.Reports.Keep)),
		slog.Bool("igdb", c.IGDB.ClientID != "" && c.IGDB.APIToken != ""),
		slog.Bool("steamgriddb", c.SteamGridDB.APIKey != ""),
		slog.Group("ice", slog.Any("stun_urls", c.ICE.StunURLs), slog.Any("turn_urls", c.ICE.TurnURLs), slog.Duration("turn_ttl", c.ICE.TurnTTL)),
		slog.String("mode", c.Mode),
		slog.Group("limits", slog.Int("plays_per_minute", c.Limits.PlaysPerMinute), slog.Int("key_changes_per_hour", c.Limits.KeyChangesPerHour)),
	)
}
