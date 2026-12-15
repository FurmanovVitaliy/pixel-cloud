package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/confkit"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/pkg/wrtc"
)

// Config is the config.
type Config struct {
	Env           string           `yaml:"environment"`
	Logger        loggerConfig     `yaml:"logger"`
	TLS           tlsConfig        `yaml:"tls"`
	HubClient     grpcClientConfig `yaml:"hub_client"`
	Scanner       scannerConfig    `yaml:"scanner"`
	ScannerSearch searchConfig     `yaml:"scanner_search"`
	Monitoring    monitoringConfig `yaml:"monitoring"`
	DebugAPI      debugAPIConfig   `yaml:"debug_api"`
	Session       sessionConfig    `yaml:"session"`
	// Resources: the gamepad and port descriptions of the resource allocators.
	Resources resourcesConfig `yaml:"resources"`
	// Location: where the station is; the hub sends a player to the station nearest them.
	Location locationConfig `yaml:"location"`
}

var (
	environments = []string{"local", "dev", "prod"}
	levels       = []string{"debug", "info", "warn", "error"}
)

// Default is the config a file starts from: what the file leaves out keeps these values, and
// what it says, a zero or false too, replaces them.
func Default() Config {
	return Config{
		Env:    "prod",
		Logger: loggerConfig{Level: "info"},
		Resources: resourcesConfig{
			ControllersDir: "./station-node/config/inputs/controllers",
			ListenersFile:  "./station-node/config/listeners/listeners.json",
		},
		Scanner:       scannerConfig{RescanInterval: 30 * time.Minute, ParallelWorkers: 4, EnableLocalScanner: true},
		ScannerSearch: searchConfig{MaxParallelScans: 8},
		Monitoring: monitoringConfig{
			CollectionInterval: 30 * time.Second, GPUType: "amd", HistorySize: 10,
			EnableCPU: true, EnableRAM: true, EnableGPU: true, EnableNET: true,
		},
		DebugAPI: debugAPIConfig{Port: "8080", Timeout: 30 * time.Second},
		Session: sessionConfig{
			ContainerPrefix:  "pixel-cloud-",
			Image:            "pixel-cloud/session:dev",
			RenderNode:       "/dev/dri/renderD128",
			NetworkMode:      "none",
			PidsLimit:        8192,
			RTPHost:          "127.0.0.1",
			StopTimeout:      10 * time.Second,
			StartTimeout:     60 * time.Second,
			ReconnectTimeout: 5 * time.Minute,
			ICEPortMin:       47000,
			ICEPortMax:       47099,
			ICEPortGuesses:   32,
			Video: sessionVideoConfig{
				Width: 1920, Height: 1080, MaxHeight: 1080, FPS: 60,
				Bitrate: 5000, MinBitrate: 3000, StationBitrate: 25000,
				GOP: 32768, PacketSize: 1400, Profile: wrtc.ProfileConstrainedBaseline,
				H265: true, AV1: true, FECMedia: 10, FECRepair: 1,
			},
			Audio:   sessionAudioConfig{Bitrate: 128000, FrameMs: 10},
			Drivers: sessionDriversConfig{Sandbox: "docker", Input: "uinput", Media: "vaapi"},
			Steam: sessionSteamConfig{
				Network: "pixel-cloud-session",
				DNS:     []string{"1.1.1.1", "9.9.9.9"},
				Seccomp: "/etc/pixel-cloud-station/seccomp/steam.json",
			},
		},
	}
}

// retired are the keys of features the station no longer has; a config installed before still
// names them, so they are passed over with a warning instead of refused.
var retired = [][]string{
	{"app"},
	{"scripts_runner"},
	{"igbd"},
	{"scanner_enricher"},
	{"scanner", "enable_igdb_enricher"},
	{"monitoring", "enable_custom"},
}

// Load reads the config at path over Default: a key the station does not know is an error, and
// so is every problem Validate finds. Retired keys it passes over are in the second result.
func Load(path string) (*Config, []string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the config path the operator gave
	if err != nil {
		return nil, nil, fmt.Errorf("read config: %w", err)
	}

	cfg, passed, err := decode(data)
	if err != nil {
		return nil, nil, fmt.Errorf("parse config %s: %w", path, err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, nil, fmt.Errorf("config %s: %w", path, err)
	}

	return &cfg, passed, nil
}

// decode reads the YAML over Default, refusing an unknown key; it names the retired keys it
// passed over.
func decode(data []byte) (Config, []string, error) {
	data, passed, err := dropRetired(data)
	if err != nil {
		return Config{}, nil, err
	}

	cfg := Default()

	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, nil, err
	}

	return cfg, passed, nil
}

// dropRetired takes the retired keys out of the YAML document and names those it found.
func dropRetired(data []byte) ([]byte, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, nil, err
	}

	if len(doc.Content) == 0 {
		return data, nil, nil
	}

	var passed []string

	for _, path := range retired {
		if dropKey(doc.Content[0], path) {
			passed = append(passed, strings.Join(path, "."))
		}
	}

	if len(passed) == 0 {
		return data, nil, nil
	}

	out, err := yaml.Marshal(&doc)

	return out, passed, err
}

// dropKey removes path from the mapping node; it reports whether the key was there.
func dropKey(node *yaml.Node, path []string) bool {
	if node.Kind != yaml.MappingNode {
		return false
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value != path[0] {
			continue
		}

		if len(path) == 1 {
			node.Content = append(node.Content[:i], node.Content[i+2:]...)
			return true
		}

		return dropKey(node.Content[i+1], path[1:])
	}

	return false
}

// locationConfig is the station's place as its owner writes it. Without it, and without
// lookup_url, the place is unknown: the station asks no one where it is.
type locationConfig struct {
	Country  string  `yaml:"country"`
	Region   string  `yaml:"region"`
	City     string  `yaml:"city"`
	Lat      float64 `yaml:"lat"`
	Lon      float64 `yaml:"lon"`
	Timezone string  `yaml:"timezone"`
	// LookupURL, over HTTPS, answers with the place of the station's address as ip-api's JSON;
	// it is asked only when no place is written above.
	LookupURL string `yaml:"lookup_url"`
}

// resourcesConfig: the defaults are relative to the repository root, where a developer runs
// the station; an installed station has them in its configuration directory.
type resourcesConfig struct {
	ControllersDir string `yaml:"controllers_dir"`
	ListenersFile  string `yaml:"listeners_file"`
}

type loggerConfig struct {
	Level  string `yaml:"level"`
	JSON   bool   `yaml:"json"`
	Source bool   `yaml:"source"`
}

type tlsConfig struct {
	CertPath string `yaml:"cert"`
	KeyPath  string `yaml:"key"`
}

type grpcClientConfig struct {
	Target string `yaml:"target"`
	Secure bool   `yaml:"secure"`
	// CA is the certificate the hub's is checked against; empty: tls.cert.
	CA string `yaml:"ca"`
}

// Scanner configuration structures.
type scannerConfig struct {
	RescanInterval     time.Duration `yaml:"rescan_interval"`
	ParallelWorkers    int           `yaml:"parallel_workers"`
	EnableLocalScanner bool          `yaml:"enable_local_scanner"`
}

type searchConfig struct {
	Catalogs         []string `yaml:"catalogs"`
	TargetNames      []string `yaml:"target_names"`
	TargetExtensions []string `yaml:"target_extensions"`
	ExcludedDirs     []string `yaml:"excluded_dirs"`
	MaxParallelScans int      `yaml:"max_parallel_scans"`
	// SteamLibraries: the Steam installations (or libraries) whose games the station brings
	// when the hub runs in the steam mode; a library list in one is followed.
	SteamLibraries []string `yaml:"steam_libraries"`
}

// Add monitoring configuration structure.
type monitoringConfig struct {
	CollectionInterval time.Duration `yaml:"collection_interval"`
	NetworkInterface   string        `yaml:"network_interface"` // empty for auto-detect
	GPUType            string        `yaml:"gpu_type"`          // amd, nvidia, intel, auto
	HistorySize        int           `yaml:"history_size"`
	EnableCPU          bool          `yaml:"enable_cpu"`
	EnableRAM          bool          `yaml:"enable_ram"`
	EnableGPU          bool          `yaml:"enable_gpu"`
	EnableNET          bool          `yaml:"enable_network"`
}

type debugAPIConfig struct {
	Enabled    bool          `yaml:"enabled"`
	Port       string        `yaml:"port"`
	AllowedIPs []string      `yaml:"allowed_ips"`
	Timeout    time.Duration `yaml:"timeout"`
}

// sessionConfig describes game sessions; its values reach the session container
// as environment variables (station-node/docker/session/README.md).
type sessionConfig struct {
	// ContainerPrefix starts the name of every container the station makes; at its start it
	// removes those left behind. A second station on the same docker, the stream bench, has its
	// own (pixel-cloud-bench-), so neither removes the other's game.
	ContainerPrefix string `yaml:"container_prefix"`
	MaxSessions     int    `yaml:"max_sessions"` // 0 disables game sessions
	Image           string `yaml:"image"`
	UsersDir        string `yaml:"users_dir"`
	RenderNode      string `yaml:"render_node"`
	// NetworkMode none keeps the game off every network, its RTP comes through unix sockets
	// in SocketDir; empty SocketDir means $XDG_RUNTIME_DIR/pixel-cloud.
	NetworkMode string `yaml:"network_mode"`
	SocketDir   string `yaml:"socket_dir"`
	// GameUser is the system user the game runs as; empty runs it as the station's user,
	// who may use docker. The user's group must be one of the station's groups.
	GameUser string `yaml:"game_user"`
	// PidsLimit caps the processes and threads of a session; MemoryLimit its memory ("8g").
	PidsLimit   int           `yaml:"pids_limit"`
	MemoryLimit string        `yaml:"memory_limit"`
	RTPHost     string        `yaml:"rtp_host"`
	StopTimeout time.Duration `yaml:"stop_timeout"`
	// StartTimeout and ReconnectTimeout limit how long a session waits for its player.
	StartTimeout     time.Duration `yaml:"start_timeout"`
	ReconnectTimeout time.Duration `yaml:"reconnect_timeout"`
	ICEServers       []string      `yaml:"ice_servers"` // STUN/TURN URLs; empty means host candidates only
	// ICEPortMin and ICEPortMax are the UDP ports the players' devices reach the station on;
	// the installer opens them in the firewall.
	ICEPortMin uint16 `yaml:"ice_port_min"`
	ICEPortMax uint16 `yaml:"ice_port_max"`
	// ICEPortGuesses is how many ports after its outside one the station announces to the
	// player, for a NAT that gives each new peer the next port; 0 or a negative value
	// announces none, and a file without the field takes the default.
	ICEPortGuesses int `yaml:"ice_port_guesses"`
	// DTLSCert is the station's persistent DTLS certificate, made by the installer;
	// empty makes a new certificate for each connection.
	DTLSCert string `yaml:"dtls_cert"`
	// IdentityKey is the station's Ed25519 identity key, base64, made by the installer; the
	// station signs the browser's handshake with it. Empty offers no handshake.
	IdentityKey string             `yaml:"identity_key"`
	Video       sessionVideoConfig `yaml:"video"`
	Audio       sessionAudioConfig `yaml:"audio"`
	// Steam: the session of the steam mode.
	Steam sessionSteamConfig `yaml:"steam"`
	// Drivers name the platform the sessions run on, one variant per axis (style p. 9).
	Drivers sessionDriversConfig `yaml:"drivers"`
}

// sessionDriversConfig names the driver of each axis: what isolates a session (sandbox), what
// gives it the player's input and what its picture is encoded on (media). The station knows
// docker, uinput, vaapi and software.
type sessionDriversConfig struct {
	Sandbox string `yaml:"sandbox"`
	Input   string `yaml:"input"`
	Media   string `yaml:"media"`
}

// sessionSteamConfig: the steam mode's session is the session image with its own
// Steam client, on the docker network Network, which reaches the internet. The installer's
// pixel-cloud-session reaches it and not the station's local network.
type sessionSteamConfig struct {
	Network string `yaml:"network"`
	// DNS: the station's own resolver is often its router, on the local network the session
	// network closes.
	DNS []string `yaml:"dns"`
	// Seccomp is the profile the installer writes (config/seccomp/steam.json), its path the
	// default so a station installed before it gets it on update; empty runs the steam mode
	// without one.
	Seccomp string `yaml:"seccomp"`
}

type sessionVideoConfig struct {
	Width  int `yaml:"width"`
	Height int `yaml:"height"`
	// MaxHeight 1440 lets a player whose screen has 2560×1440 pixels or more play at 2560×1440;
	// anything less keeps every session at Width×Height. Off by default:
	// 1440p wants more bitrate than the station's Wi-Fi or the relay may carry.
	MaxHeight int `yaml:"max_height"`
	FPS       int `yaml:"fps"`
	// Bitrate is what the stream starts at and the most a player gets; the player's browser
	// brings it down to MinBitrate at the least when its network asks for it.
	Bitrate    int `yaml:"bitrate"`     // kbit/s
	MinBitrate int `yaml:"min_bitrate"` // kbit/s
	// StationBitrate is the most all the sessions' video takes together while two or more
	// stream at once: two players on the station's Wi-Fi each took its whole room and
	// froze together. 25 Mbit/s is the default; 0 or less shares nothing.
	StationBitrate int `yaml:"station_bitrate"` // kbit/s
	// GOP is the longest distance between key frames; the browser asks for one when it needs it.
	// The most the patched vah265enc takes (32768, 9 min at 60 fps; vah264enc 1024): each key
	// frame of hundreds of packets is a chance to stop the picture, and at 1024 the
	// page cut the bitrate after 9 of its 21 cuts in a home run, one every 17 s.
	GOP        int `yaml:"gop"`
	PacketSize int `yaml:"pkt_size"`
	// Profile is the H.264 profile: constrained-baseline, main or high. The container
	// encodes with it and the station announces it to the browser.
	Profile string `yaml:"profile"`
	// H265 offers the player's browser H.265 besides H.264: about 40% less bitrate
	// for the same picture where the browser takes it.
	H265 bool `yaml:"h265"`
	// AV1 offers AV1 last: only a browser that answers with it alone gets it — the
	// TV app, whose hardware decodes it.
	AV1 bool `yaml:"av1"`
	// FECMedia and FECRepair: FlexFEC-03 beside the video, FECRepair repair packets for every
	// FECMedia video packets; the browser rebuilds a lost packet without asking for it again.
	// 10 and 1 cost ~10 % of the bitrate; either zero turns it off.
	FECMedia  uint32 `yaml:"fec_media"`
	FECRepair uint32 `yaml:"fec_repair"`
}

// FEC is FECMedia and FECRepair.
func (v sessionVideoConfig) FEC() (media, repair uint32) {
	return v.FECMedia, v.FECRepair
}

type sessionAudioConfig struct {
	Bitrate int `yaml:"bitrate"` // bit/s
	FrameMs int `yaml:"frame_ms"`
}

// containerPrefix is what a container name may start with: docker's names, ending with a dash.
var containerPrefix = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*-$`)

// Validate checks the config and reports every problem at once.
func (c *Config) Validate() error {
	var errs []error

	check := func(ok bool, msg string) {
		if !ok {
			errs = append(errs, errors.New(msg))
		}
	}

	check(slices.Contains(environments, c.Env), "environment: local, dev or prod")
	check(slices.Contains(levels, c.Logger.Level), "logger.level: debug, info, warn or error")
	check(c.HubClient.Target != "", "hub_client.target is required")
	check(len(c.ScannerSearch.TargetExtensions) > 0, "scanner_search.target_extensions: at least one")
	check(len(c.ScannerSearch.Catalogs) > 0, "scanner_search.catalogs: at least one")
	check(c.Session.MaxSessions >= 0, "session.max_sessions must not be negative")
	check(slices.Contains([]string{wrtc.ProfileConstrainedBaseline, wrtc.ProfileMain, wrtc.ProfileHigh}, c.Session.Video.Profile),
		"session.video.profile: constrained-baseline, main or high")
	check(containerPrefix.MatchString(c.Session.ContainerPrefix),
		"session.container_prefix: lower-case letters, digits and dashes, ending with a dash")
	check(c.Session.ICEPortMin != 0 && c.Session.ICEPortMin <= c.Session.ICEPortMax,
		"session.ice_port_min must be a port not above ice_port_max")
	check(c.Session.MaxSessions == 0 || c.Session.UsersDir != "", "session.users_dir is required when max_sessions is greater than 0")
	check(c.Session.Steam.Network != "" && c.Session.Steam.Network != "none",
		"session.steam.network: a docker network that reaches the internet; Steam needs it")
	check(c.Session.MaxSessions == 0 || c.Session.RuntimeSocketDir() != "",
		"session.socket_dir is required when XDG_RUNTIME_DIR is not set")

	if err := c.Location.validate(); err != nil {
		errs = append(errs, err)
	}

	if c.Env == "prod" {
		if err := c.prodIssues().Err(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// RuntimeSocketDir is where the RTP sockets of sessions without network are bound:
// socket_dir, else $XDG_RUNTIME_DIR/pixel-cloud; empty when there is neither. There is no
// fallback in the shared /tmp, where another user could prepare the directory. A unix socket
// path is at most 107 bytes, so the directory is kept short.
func (s sessionConfig) RuntimeSocketDir() string {
	if s.SocketDir != "" {
		return s.SocketDir
	}

	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "pixel-cloud")
	}

	return ""
}

// prodIssues: what must hold for a station in production.
func (c *Config) prodIssues() confkit.ProdIssues {
	var p confkit.ProdIssues
	p.Require(c.HubClient.Secure, "hub_client.secure is off")
	p.Require(!c.DebugAPI.Enabled, "debug_api is enabled")
	p.Require(c.Session.MaxSessions == 0 || c.Session.NetworkMode == "none", "session.network_mode lets the game reach the network")
	p.Require(c.Session.MaxSessions == 0 || c.Session.GameUser != "", "session.game_user is empty: the game runs as the station's user, who may use docker")
	p.Require(c.Session.MaxSessions == 0 || c.Session.Steam.Network == "pixel-cloud-session",
		"session.steam.network: only pixel-cloud-session keeps the game off the station's local network")
	p.Require(c.Session.MaxSessions == 0 || c.Session.Steam.Seccomp != "",
		"session.steam.seccomp is empty: the steam mode's sessions run without a seccomp profile")

	return p
}

// LogValue implements slog.LogValuer for logging the config.
func (c *Config) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("env", c.Env),
	}

	// Add server configuration
	attrs = append(attrs, c.logServerConfig()...)

	// Add database configuration

	// Add application configuration
	attrs = append(attrs, c.logApplicationConfig()...)

	return slog.GroupValue(attrs...)
}

func (c *Config) logServerConfig() []slog.Attr {
	attrs := []slog.Attr{
		slog.Group(
			"logger",
			slog.String("level", c.Logger.Level),
			slog.Bool("json", c.Logger.JSON),
			slog.Bool("source", c.Logger.Source),
		),
		slog.Group(
			"tls",
			slog.String("cert_file", c.TLS.CertPath),
			slog.String("key_file", c.TLS.KeyPath),
		),
		slog.Group(
			"hub_client",
			slog.String("target", c.HubClient.Target),
			slog.Bool("secure", c.HubClient.Secure),
			slog.String("ca", c.HubClient.CA),
		),
		slog.Group(
			"resources",
			slog.String("controllers_dir", c.Resources.ControllersDir),
			slog.String("listeners_file", c.Resources.ListenersFile),
		),
	}

	// Add debug API config if enabled
	if c.DebugAPI.Enabled {
		attrs = append(attrs, slog.Group(
			"debug_api",
			slog.Bool("enabled", c.DebugAPI.Enabled),
			slog.String("port", c.DebugAPI.Port),
			slog.Any("allowed_ips", StringsLogValue("allowed_ips_", c.DebugAPI.AllowedIPs)),
			slog.Duration("timeout", c.DebugAPI.Timeout),
		))
	}

	return attrs
}

func (c *Config) logApplicationConfig() []slog.Attr {
	return []slog.Attr{
		slog.String("app_secret", "REMOVED"),
		slog.Group(
			"scanner",
			slog.Duration("rescan_interval", c.Scanner.RescanInterval),
			slog.Int("parallel_workers", c.Scanner.ParallelWorkers),
			slog.Bool("enable_local_scanner", c.Scanner.EnableLocalScanner),
			slog.Group(
				"scanner_search",
				slog.Any("catalogs", StringsLogValue("catalogs_", c.ScannerSearch.Catalogs)),
				slog.Any("target_names", StringsLogValue("target_names_", c.ScannerSearch.TargetNames)),
				slog.Any("target_extensions", StringsLogValue("target_extensions_", c.ScannerSearch.TargetExtensions)),
				slog.Any("excluded_dirs", StringsLogValue("excluded_dirs_", c.ScannerSearch.ExcludedDirs)),
				slog.Int("max_parallel_scans", c.ScannerSearch.MaxParallelScans),
			),
		),
		slog.Group(
			"monitoring",
			slog.Duration("collection_interval", c.Monitoring.CollectionInterval),
			slog.String("gpu_type", c.Monitoring.GPUType),
			slog.String("network_interface", c.Monitoring.NetworkInterface),
			slog.Bool("enable_cpu", c.Monitoring.EnableCPU),
			slog.Bool("enable_ram", c.Monitoring.EnableRAM),
			slog.Bool("enable_gpu", c.Monitoring.EnableGPU),
			slog.Bool("enable_network", c.Monitoring.EnableNET),
			slog.Int("history_size", c.Monitoring.HistorySize),
		),
		slog.Group(
			"session",
			slog.Int("max_sessions", c.Session.MaxSessions),
			slog.String("image", c.Session.Image),
			slog.String("users_dir", c.Session.UsersDir),
			slog.String("render_node", c.Session.RenderNode),
			slog.String("network_mode", c.Session.NetworkMode),
			slog.String("rtp_host", c.Session.RTPHost),
		),
	}
}

// StringsLogValue groups the strings as log attributes keyed index0, index1, ...
func StringsLogValue(index string, extensions []string) slog.Value {
	attrs := make([]slog.Attr, 0, len(extensions))

	for i, v := range extensions {
		attrs = append(attrs, slog.String(index+strconv.Itoa(i), v))
	}

	return slog.GroupValue(attrs...)
}

func (l locationConfig) validate() error {
	if l.Lat < -90 || l.Lat > 90 || l.Lon < -180 || l.Lon > 180 {
		return errors.New("location: lat is within ±90 and lon within ±180")
	}

	if l.LookupURL != "" && !strings.HasPrefix(l.LookupURL, "https://") {
		return errors.New("location.lookup_url: only https")
	}

	return nil
}
