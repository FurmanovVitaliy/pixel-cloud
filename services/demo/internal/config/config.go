package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/confkit"
)

// Config is the showcase's configuration, in the order of config/source-demo.example.yaml.
type Config struct {
	Env    string `yaml:"environment"`
	Logger Logger `yaml:"logger"`
	App    App    `yaml:"app"`
	// HTTP is the visitors' API, behind the site's proxy.
	HTTP HTTP `yaml:"http_server"`
	// Station is the listener the showcase's station connects to.
	Station Station `yaml:"station"`
	// SiteOrigin is the site's origin, such as https://play.example.com: the API refuses a
	// browser's request from another. Empty lets every origin in (not in prod).
	SiteOrigin string `yaml:"site_origin"`
	// BehindProxy: the visitor's address is the proxy's X-Forwarded-For, from loopback only.
	BehindProxy bool `yaml:"behind_proxy"`
	// StunURLs are the ICE servers visitors get: STUN only, the showcase gives no relay.
	StunURLs []string `yaml:"stun_urls"`
	Limits   Limits   `yaml:"limits"`
	// Games describe the station's games for the catalog.
	Games []Game `yaml:"games"`
}

// App names the service in logs.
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

// HTTP configures the visitors' server.
type HTTP struct {
	Host         string        `yaml:"host"`
	Port         int           `yaml:"port"`
	IdleTimeout  time.Duration `yaml:"idle_timeout"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
	// ShutdownTimeout bounds how long the server waits for requests in flight on a stop.
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

// Station configures the station's listener: TLS with a certificate the station is given as
// its hub's CA.
type Station struct {
	Host       string `yaml:"host"`
	Port       int    `yaml:"port"`
	TLSEnabled bool   `yaml:"tls_enabled"`
	Cert       string `yaml:"cert"`
	Key        string `yaml:"key"`
}

// Limits are the showcase's limits.
type Limits struct {
	// SessionDuration is the longest a session lives.
	SessionDuration time.Duration `yaml:"session_duration"`
	// DisconnectTimeout is how long a session waits for its visitor.
	DisconnectTimeout time.Duration `yaml:"disconnect_timeout"`
	// PlaysPerMinute bounds the sessions one client address starts in a minute.
	PlaysPerMinute int `yaml:"plays_per_minute"`
	// SignalingMessagesPerSecond and SignalingMessageBurst bound a visitor's signaling messages.
	SignalingMessagesPerSecond int `yaml:"signaling_messages_per_second"`
	SignalingMessageBurst      int `yaml:"signaling_message_burst"`
}

// Game is the catalog's card of a game. Match is a part of the game's name or folder on the
// station.
type Game struct {
	Match       string   `yaml:"match"`
	Name        string   `yaml:"name"`
	URL         string   `yaml:"url"`
	Poster      string   `yaml:"poster"`
	Screenshots []string `yaml:"screenshots"`
	Rating      float32  `yaml:"rating"`
	Summary     string   `yaml:"summary"`
	Genres      []string `yaml:"genres"`
	ReleaseDate int32    `yaml:"release_date"`
	AgeRating   string   `yaml:"age_rating"`
	Publisher   string   `yaml:"publisher"`
	Developer   string   `yaml:"developer"`
}

// environments the showcase knows; prod adds the rules of prodIssues.
var environments = []string{"local", "dev", "prod"}

// levels are the log levels the logger section may name.
var levels = []string{"debug", "info", "warn", "error"}

// Default is the configuration a file starts from: what it leaves out keeps these values.
func Default() Config {
	return Config{
		Env:    "prod",
		Logger: Logger{Level: "info", JSON: true},
		App:    App{Name: "demo", Version: "1.0.0"},
		HTTP: HTTP{
			Host:            "127.0.0.1",
			Port:            8090,
			IdleTimeout:     60 * time.Second,
			ReadTimeout:     10 * time.Second,
			WriteTimeout:    10 * time.Second,
			ShutdownTimeout: 5 * time.Second,
		},
		Station: Station{Host: "127.0.0.1", Port: 44050, TLSEnabled: true},
		Limits: Limits{
			SessionDuration:            5 * time.Minute,
			DisconnectTimeout:          15 * time.Second,
			PlaysPerMinute:             5,
			SignalingMessagesPerSecond: 10,
			SignalingMessageBurst:      50,
		},
	}
}

// Load reads the file at path over Default and validates the result. A key the configuration
// does not know is an error: a typo must not silently leave a default in place.
func Load(path string) (*Config, error) {
	if path == "" {
		return nil, errors.New("no config: pass -config or set CONFIG_PATH")
	}

	data, err := os.ReadFile(path) //nolint:gosec // the config path the operator gave
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	cfg := Default()

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}

	return &cfg, nil
}

// Validate reports every problem of the configuration at once.
func (c *Config) Validate() error { //nolint:gocyclo // the checks are one per field
	var errs []error

	check := func(ok bool, msg string) {
		if !ok {
			errs = append(errs, errors.New(msg))
		}
	}

	check(c.App.Name != "" && c.App.Version != "", "app name and version are required")
	check(slices.Contains(environments, c.Env), "environment must be one of local, dev, prod")
	check(slices.Contains(levels, c.Logger.Level), "logger level must be one of debug, info, warn, error")

	check(c.HTTP.Host != "" && validPort(c.HTTP.Port), "http_server: host and a port are required")
	check(c.HTTP.IdleTimeout > 0 && c.HTTP.ReadTimeout > 0 && c.HTTP.WriteTimeout > 0 && c.HTTP.ShutdownTimeout > 0,
		"http_server: the timeouts must be greater than 0")

	check(c.Station.Host != "" && validPort(c.Station.Port), "station: host and a port are required")
	check(!c.Station.TLSEnabled || (c.Station.Cert != "" && c.Station.Key != ""), "station: tls_enabled needs cert and key")

	check(c.SiteOrigin == "" || validOrigin(c.SiteOrigin), "site_origin must be a scheme and a host, such as https://play.example.com")

	check(c.Limits.SessionDuration > 0 && c.Limits.DisconnectTimeout > 0, "limits: session_duration and disconnect_timeout must be greater than 0")
	check(c.Limits.PlaysPerMinute >= 0, "limits: plays_per_minute must be non-negative")
	check(c.Limits.SignalingMessagesPerSecond > 0 && c.Limits.SignalingMessageBurst > 0, "limits: signaling messages must be allowed")

	for i := range c.Games {
		check(c.Games[i].Match != "" && c.Games[i].Name != "", fmt.Sprintf("games[%d]: match and name are required", i))
	}

	if c.Env == "prod" {
		errs = append(errs, c.prodIssues().Err())
	}

	return errors.Join(errs...)
}

func validPort(p int) bool { return p > 0 && p < 1<<16 }

func validOrigin(s string) bool {
	u, err := url.Parse(s)

	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.Path == "" && u.RawQuery == ""
}

// prodIssues: what must hold for the showcase in production.
func (c *Config) prodIssues() confkit.ProdIssues {
	var p confkit.ProdIssues
	p.Require(c.Station.TLSEnabled, "station.tls_enabled is off")
	p.Require(c.SiteOrigin != "", "site_origin is not set: any site's page may use the showcase")
	p.Require(c.BehindProxy, "behind_proxy is off: every visitor would share the proxy's address and its limit")

	return p
}

// LogValue is the configuration as the start of the log shows it; it holds no secrets.
func (c *Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("environment", c.Env),
		slog.Group("app", slog.String("name", c.App.Name), slog.String("version", c.App.Version)),
		slog.Group("http_server", slog.String("host", c.HTTP.Host), slog.Int("port", c.HTTP.Port)),
		slog.Group("station", slog.String("host", c.Station.Host), slog.Int("port", c.Station.Port),
			slog.Bool("tls_enabled", c.Station.TLSEnabled), slog.String("cert", c.Station.Cert)),
		slog.String("site_origin", c.SiteOrigin),
		slog.Bool("behind_proxy", c.BehindProxy),
		slog.Any("stun_urls", c.StunURLs),
		slog.Group("limits",
			slog.Duration("session_duration", c.Limits.SessionDuration),
			slog.Duration("disconnect_timeout", c.Limits.DisconnectTimeout),
			slog.Int("plays_per_minute", c.Limits.PlaysPerMinute),
		),
		slog.Int("games", len(c.Games)),
	)
}
