// Package e2e runs a player's path through the whole system: scripts/smoke/smoke.sh brings the
// system up, and the e2e-tagged TestSmoke plays a game on it as a browser would, without one.
package e2e

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// loginIterations is the page's (frontend/src/entities/keys/lib/password.ts — LOGIN_ITERATIONS).
const loginIterations = 600_000

// loginValue is what the page logs in with instead of the password: PBKDF2-SHA256 of the
// password, salted with the account's email, as 64 hex digits. An account made with the plain
// password could not log in from the page.
func loginValue(email, password string) (string, error) {
	salt := "pixel-cloud login v1\x00" + strings.ToLower(strings.TrimSpace(email))

	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), loginIterations, 32)
	if err != nil {
		return "", err
	}

	return hex.EncodeToString(key), nil
}
