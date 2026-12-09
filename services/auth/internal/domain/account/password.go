package account

import (
	"crypto/rand"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// NormalizeEmail is the stored form of an email: trimmed and in lower case. Emails are looked up
// without regard to case: a phone may capitalise the first letter of what the player types.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// HashPassword is the bcrypt hash of a password, or of a code sent by email.
func HashPassword(password string) (string, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashedPassword), nil
}

// ComparePassword is nil when the password is the one hashed.
func ComparePassword(hashedPassword []byte, password string) error {
	return bcrypt.CompareHashAndPassword(hashedPassword, []byte(password))
}

// decoyHash is a bcrypt hash of random bytes that no password matches, made on first use.
var decoyHash = sync.OnceValue(func() []byte {
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)

	hash, _ := bcrypt.GenerateFromPassword(secret, bcrypt.DefaultCost)

	return hash
})

// SpendCompare takes as long as ComparePassword against a real hash and matches nothing: a login
// with an email of no account, or of an account without a password, answers no faster than a
// wrong password, so the time tells no one which emails have accounts.
func SpendCompare(password string) {
	_ = bcrypt.CompareHashAndPassword(decoyHash(), []byte(password))
}
