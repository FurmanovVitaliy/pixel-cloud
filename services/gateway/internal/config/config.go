package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"slices"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/confkit"
)

// Config is the gateway's configuration, in the order of config/source-gateway.example.yaml.
type Config struct {
	Env    string `yaml:"environment"`
	Logger Logger `yaml:"logger"`
	App    App    `yaml:"app"`
	HTTP   HTTP   `yaml:"http_server"`
	TLS    TLS    `yaml:"tls"`
	Cors   Cors   `yaml:"cors"`
	// BehindProxy: the browser reaches the gateway through the proxy on the same VPS, which
	// names the client in X-Forwarded-For.
	BehindProxy bool `yaml:"behind_proxy"`
	// DevClientIP, on a local run only, is the address every request is taken to come from: the
	// peer is loopback there, and the hub places a player by a public address.
	DevClientIP string  `yaml:"dev_client_ip"`
	Limits      Limits  `yaml:"limits"`
	Clients     Clients `yaml:"clients"`
}

// Limits bound what one client address, and the copy as a whole, may ask of the gateway.
type Limits struct {
	// GuessesPerMinute bounds the routes a guesser would hammer: logins, codes, password resets.
	GuessesPerMinute int `yaml:"guesses_per_minute"`
	// WritesPerMinute bounds every request but GET, HEAD and OPTIONS.
	WritesPerMinute int `yaml:"writes_per_minute"`
	// SignalingPerAddress bounds the open signaling WebSockets of one address (an IPv4 address or an
	// IPv6 /64): a household or a carrier's NAT holds several players.
	SignalingPerAddress int `yaml:"signaling_per_address"`
	// SignalingTotal bounds the open signaling WebSockets of the copy: about 96 KiB each.
	SignalingTotal int `yaml:"signaling_total"`
	// SignalingMessagesPerSecond and SignalingMessageBurst bound a client's messages on one
	// WebSocket: an answer and a few dozen ICE candidates at the start, almost nothing after.
	SignalingMessagesPerSecond int `yaml:"signaling_messages_per_second"`
	SignalingMessageBurst      int `yaml:"signaling_message_burst"`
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

// HTTP configures the server browsers, the TV and stations reach.
type HTTP struct {
	Host         string        `yaml:"host"`
	Port         string        `yaml:"port"`
	IdleTimeout  time.Duration `yaml:"idle_timeout"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
	// ShutdownTimeout bounds how long the server waits for requests in flight on a stop.
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

// TLS names the certificate the server presents and the clients to auth and the hub trust.
type TLS struct {
	CertPath string `yaml:"cert"`
	KeyPath  string `yaml:"key"`
}

// Cors is the CORS policy of the site's origins.
type Cors struct {
	AllowedOrigins   []string `yaml:"allowed_origins"`
	AllowedMethods   []string `yaml:"allowed_methods"`
	AllowedHeaders   []string `yaml:"allowed_headers"`
	ExposedHeaders   []string `yaml:"exposed_headers"`
	AllowCredentials bool     `yaml:"allow_credentials"`
	MaxAge           int      `yaml:"max_age"`
	Debug            bool     `yaml:"debug"`
}

// Client is a gRPC service the gateway proxies to.
type Client struct {
	Route   string `yaml:"route"`
	Address string `yaml:"address"`
	// Timeout bounds each call proxied to the service (for example POST /play waits for the
	// station to start the container); 0 leaves calls to the HTTP write timeout. Calls are
	// never repeated: a repeated POST /play could start a second container.
	Timeout time.Duration `yaml:"timeout"`
	Secure  bool          `yaml:"secure"`
}

// Clients are the services behind the gateway.
type Clients struct {
	Auth Client `yaml:"auth_client"`
	Hub  Client `yaml:"hub_client"`
	// CA is the certificate a secure service's certificate is checked against; empty takes
	// tls.cert, the one certificate all services shared before each had its own.
	CA string `yaml:"ca"`
	// Cert and Key are the gateway's client certificate, with the URI SAN
	// spiffe://pixelcloud/gateway: the services let it call only the methods their rules give the
	// gateway. Empty: no client
	// certificate, and a service that asks for one refuses the gateway.
	Cert string `yaml:"cert"`
	Key  string `yaml:"key"`
}

// environments the gateway knows; prod adds the rules of prodIssues.
var environments = []string{"local", "dev", "prod"}

// levels are the log levels the logger section may name.
var levels = []string{"debug", "info", "warn", "error"}

// Default is the configuration a file starts from: what it leaves out keeps these values.
// Booleans default to false, the safe side.
func Default() Config {
	return Config{
		Env:    "prod",
		Logger: Logger{Level: "info", JSON: true},
		HTTP: HTTP{
			Host:            "localhost",
			Port:            "8080",
			IdleTimeout:     60 * time.Second,
			ReadTimeout:     60 * time.Second,
			WriteTimeout:    60 * time.Second,
			ShutdownTimeout: 10 * time.Second,
		},
		Cors: Cors{MaxAge: 300},
		Limits: Limits{
			GuessesPerMinute:           30,
			WritesPerMinute:            120,
			SignalingPerAddress:        10,
			SignalingTotal:             12_000,
			SignalingMessagesPerSecond: 10,
			SignalingMessageBurst:      50,
		},
	}
}

// Load reads the file at path over Default and validates the result. A key the configuration
// does not know is an error: a typo must not silently leave a default in place.
func Load(path string) (*Config, error) {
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

	check(c.HTTP.Host != "", "http server host is required")
	check(c.HTTP.Port != "", "http server port is required")
	check(c.HTTP.IdleTimeout > 0, "http server idle timeout must be greater than 0")
	check(c.HTTP.ReadTimeout > 0, "http server read timeout must be greater than 0")
	check(c.HTTP.WriteTimeout > 0, "http server write timeout must be greater than 0")
	check(c.HTTP.ShutdownTimeout > 0, "http server shutdown timeout must be greater than 0")

	check(c.TLS.CertPath != "", "tls cert path is required")
	check(c.TLS.KeyPath != "", "tls key path is required")

	check(len(c.Cors.AllowedOrigins) > 0, "cors allowed origins is required")
	check(len(c.Cors.AllowedMethods) > 0, "cors allowed methods is required")
	check(len(c.Cors.AllowedHeaders) > 0, "cors allowed headers is required")
	check(c.Cors.MaxAge >= 0, "cors max age must be non-negative")

	check(c.DevClientIP == "" || (c.Env == "local" && validIP(c.DevClientIP)), "dev_client_ip must be an IP address, and only with environment local")
	check(c.Limits.GuessesPerMinute > 0 && c.Limits.WritesPerMinute > 0, "limits: requests per minute must be greater than 0")
	check(c.Limits.SignalingPerAddress > 0 && c.Limits.SignalingTotal >= c.Limits.SignalingPerAddress,
		"limits: signaling_per_address must be greater than 0 and signaling_total at least as much")
	check(c.Limits.SignalingMessagesPerSecond > 0 && c.Limits.SignalingMessageBurst > 0, "limits: signaling messages must be allowed")
	check(c.Clients.Auth.Address != "", "clients.auth_client.address is required")
	check(c.Clients.Hub.Address != "", "clients.hub_client.address is required")
	check((c.Clients.Cert == "") == (c.Clients.Key == ""), "clients.cert and clients.key go together")
	check(c.Clients.Auth.Timeout >= 0, "clients.auth_client.timeout must be non-negative")
	check(c.Clients.Hub.Timeout >= 0, "clients.hub_client.timeout must be non-negative")

	if c.Env == "prod" {
		errs = append(errs, c.prodIssues().Err())
	}

	return errors.Join(errs...)
}

func validIP(s string) bool {
	_, err := netip.ParseAddr(s)
	return err == nil
}

// prodIssues: what must hold for the gateway in production.
func (c *Config) prodIssues() confkit.ProdIssues {
	var p confkit.ProdIssues
	p.Require(c.Clients.Auth.Secure, "clients.auth_client.secure is off")
	p.Require(c.Clients.Hub.Secure, "clients.hub_client.secure is off")
	p.Require(!c.Cors.Debug, "cors.debug is on")

	return p
}

// LogValue is the configuration as the start of the log shows it; it holds no secrets.
func (c *Config) LogValue() slog.Value {
	client := func(name string, cl Client) slog.Attr {
		return slog.Group(name,
			slog.String("route", cl.Route),
			slog.String("address", cl.Address),
			slog.Duration("timeout", cl.Timeout),
			slog.Bool("secure", cl.Secure),
		)
	}

	return slog.GroupValue(
		slog.String("environment", c.Env),
		slog.Group("logger",
			slog.String("level", c.Logger.Level),
			slog.Bool("json", c.Logger.JSON),
			slog.Bool("source", c.Logger.Source),
		),
		slog.Group("app", slog.String("name", c.App.Name), slog.String("version", c.App.Version)),
		slog.Group("http_server",
			slog.String("host", c.HTTP.Host),
			slog.String("port", c.HTTP.Port),
			slog.Duration("idle_timeout", c.HTTP.IdleTimeout),
			slog.Duration("read_timeout", c.HTTP.ReadTimeout),
			slog.Duration("write_timeout", c.HTTP.WriteTimeout),
			slog.Duration("shutdown_timeout", c.HTTP.ShutdownTimeout),
		),
		slog.Group("tls", slog.String("cert", c.TLS.CertPath), slog.String("key", c.TLS.KeyPath)),
		slog.Group("cors",
			slog.Any("allowed_origins", c.Cors.AllowedOrigins),
			slog.Any("allowed_methods", c.Cors.AllowedMethods),
			slog.Any("allowed_headers", c.Cors.AllowedHeaders),
			slog.Bool("allow_credentials", c.Cors.AllowCredentials),
			slog.Int("max_age", c.Cors.MaxAge),
			slog.Bool("debug", c.Cors.Debug),
		),
		slog.Bool("behind_proxy", c.BehindProxy),
		slog.String("dev_client_ip", c.DevClientIP),
		slog.Group("limits",
			slog.Int("guesses_per_minute", c.Limits.GuessesPerMinute),
			slog.Int("writes_per_minute", c.Limits.WritesPerMinute),
			slog.Int("signaling_per_address", c.Limits.SignalingPerAddress),
			slog.Int("signaling_total", c.Limits.SignalingTotal),
			slog.Int("signaling_messages_per_second", c.Limits.SignalingMessagesPerSecond),
			slog.Int("signaling_message_burst", c.Limits.SignalingMessageBurst),
		),
		slog.Group("clients", client("auth_client", c.Clients.Auth), client("hub_client", c.Clients.Hub),
			slog.String("ca", c.Clients.CA), slog.String("cert", c.Clients.Cert)),
	)
}
