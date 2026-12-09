// Package ice tells a player's browser what to make its connection to a station through:
// STUN servers and the VPS's relay, for when no direct path is found.
package ice

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // the relay's REST API password scheme is HMAC-SHA1
	"encoding/base64"
	"fmt"
	"time"
)

// Config is the config.
type Config struct {
	StunURLs []string
	// TurnURLs are the relay's addresses; without them only STUN is given.
	TurnURLs []string
	// TurnSecret is the relay's static-auth-secret: the hub makes the passwords, the relay
	// checks them, and the secret leaves neither.
	TurnSecret string
	// TurnTTL is how long a password lasts; the relay refuses it afterwards, also for a
	// connection made before.
	TurnTTL time.Duration
}

// Server has the fields of the browser's RTCIceServer.
type Server struct {
	URLs       []string
	Username   string
	Credential string
}

// Servers lists the servers for the user; the relay's password is the user's own and ends
// TurnTTL after now.
func (c Config) Servers(user string, now time.Time) []Server {
	var servers []Server
	if len(c.StunURLs) > 0 {
		servers = append(servers, Server{URLs: c.StunURLs})
	}

	if len(c.TurnURLs) > 0 && c.TurnSecret != "" {
		// The scheme of coturn's use-auth-secret: the name carries the time it ends at.
		username := fmt.Sprintf("%d:%s", now.Add(c.TurnTTL).Unix(), user)
		mac := hmac.New(sha1.New, []byte(c.TurnSecret))
		mac.Write([]byte(username))
		servers = append(servers, Server{
			URLs:       c.TurnURLs,
			Username:   username,
			Credential: base64.StdEncoding.EncodeToString(mac.Sum(nil)),
		})
	}

	return servers
}
