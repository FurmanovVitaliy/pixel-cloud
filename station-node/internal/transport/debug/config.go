package debug

import "time"

// Config holds debug API server configuration.
type Config struct {
	Enabled    bool          `yaml:"enabled" env-default:"false"`
	Port       string        `yaml:"port" env-default:"8080"`
	AllowedIPs []string      `yaml:"allowed_ips"`
	Timeout    time.Duration `yaml:"timeout" env-default:"30s"`
}
