package ice_test

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"
	"github.com/stretchr/testify/assert"
)

func TestServers_RelayPasswordIsTheUsersAndEnds(t *testing.T) {
	t.Parallel()

	cfg := ice.Config{
		StunURLs:   []string{"stun:stun.example:3478"},
		TurnURLs:   []string{"turn:vps.example:3478?transport=udp"},
		TurnSecret: "test-turn-secret-0000",
		TurnTTL:    24 * time.Hour,
	}

	servers := cfg.Servers("user_2", time.Unix(1700000000, 0))

	// The password is the base64 of the HMAC-SHA1 of the user name under the secret, as the
	// relay computes it.
	mac := hmac.New(sha1.New, []byte("test-turn-secret-0000"))
	mac.Write([]byte("1700086400:user_2"))
	password := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	assert.Equal(t, []ice.Server{
		{URLs: []string{"stun:stun.example:3478"}},
		{
			URLs:       []string{"turn:vps.example:3478?transport=udp"},
			Username:   "1700086400:user_2",
			Credential: password,
		},
	}, servers)
}

func TestServers_WithoutRelayOnlyStun(t *testing.T) {
	t.Parallel()

	stun := []string{"stun:stun.example:3478"}

	assert.Equal(t, []ice.Server{{URLs: stun}}, ice.Config{StunURLs: stun}.Servers("user_2", time.Now()))
	assert.Equal(t, []ice.Server{{URLs: stun}},
		ice.Config{StunURLs: stun, TurnURLs: []string{"turn:vps.example:3478"}}.Servers("user_2", time.Now()),
		"a relay without its secret is not offered")
	assert.Empty(t, ice.Config{}.Servers("user_2", time.Now()))
}
