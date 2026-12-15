package invites

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"strings"
	"time"
)

// TTL is how long an invite can be used.
const TTL = 7 * 24 * time.Hour

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewCode returns a new code of 128 random bits and the hash to store in its place.
func NewCode() (code string, hash []byte, err error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil { //coverage:ignore crypto/rand does not fail
		return "", nil, err
	}

	code = strings.ToLower(encoding.EncodeToString(b))

	return code, Hash(code), nil
}

// Hash is the stored form of a code. Case and surrounding spaces do not matter: codes are
// typed by people.
func Hash(code string) []byte {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(code))))
	return sum[:]
}
