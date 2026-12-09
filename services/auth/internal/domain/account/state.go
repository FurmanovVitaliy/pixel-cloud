package account

import (
	"crypto/rand"
	"encoding/hex"
)

// NewState makes the state of an OAuth login or a Steam link: 256 random bits, so it is neither
// guessed nor collides.
func NewState() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil { //coverage:ignore crypto/rand does not fail
		return "", err
	}

	return hex.EncodeToString(raw), nil
}
