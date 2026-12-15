package sessions

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
)

// newSecret is length random bytes in hex: the secret a session's refresh tokens are signed with.
func newSecret(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil { //coverage:ignore crypto/rand does not fail
		return "", err
	}

	return hex.EncodeToString(bytes), nil
}

// hashToken is the SHA-256 of a refresh token in hex: the session keeps the hash, not the token.
func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// newID is a session's id: a random UUID.
func newID() (string, error) {
	id, err := uuid.NewRandom()
	if err != nil { //coverage:ignore crypto/rand does not fail
		return "", fmt.Errorf("failed to generate UUID: %w", err)
	}

	return id.String(), nil
}
