package hub

import "time"

// Config sizes the station's queues to the hub and paces its link.
type Config struct {
	SendChannelSize int
	RecvChannelSize int
	InterlinkConfig grpcClientConfig
}

type grpcClientConfig struct {
	MaxRetries     int
	RetryInterval  time.Duration
	SendTimeout    time.Duration
	ReceiveTimeout time.Duration
	MaxBackoff     time.Duration
}

// DefaultConfig returns default configuration for station node.
func DefaultConfig() *Config {
	return &Config{
		SendChannelSize: 100,
		RecvChannelSize: 100,
		InterlinkConfig: grpcClientConfig{
			MaxRetries:     5,
			RetryInterval:  5 * time.Second,
			SendTimeout:    5 * time.Second,
			ReceiveTimeout: 30 * time.Second,
			MaxBackoff:     30 * time.Second, // the hub may restart; a station must come back soon
		},
	}
}
