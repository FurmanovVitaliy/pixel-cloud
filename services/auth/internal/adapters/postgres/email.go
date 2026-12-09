package postgres

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EmailCodec keeps emails out of the database in the clear: a user is found by
// an HMAC of their email, and the email itself is stored sealed with AES-256-GCM. Both keys
// live in the auth config, never in the database, so a dump or a backup of it shows no
// email.
type EmailCodec struct {
	hmacKey []byte
	aead    cipher.AEAD
}

// NewEmailCodec takes the HMAC key and the encryption key, 32 bytes each.
func NewEmailCodec(hmacKey, encKey []byte) (*EmailCodec, error) {
	if len(hmacKey) != 32 || len(encKey) != 32 {
		return nil, errors.New("the email keys must be 32 bytes each")
	}

	block, err := aes.NewCipher(encKey)
	if err != nil { //coverage:ignore AES takes the 32-byte key checked above
		return nil, err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil { //coverage:ignore GCM takes any AES block
		return nil, err
	}

	return &EmailCodec{hmacKey: hmacKey, aead: aead}, nil
}

// Lookup is what a user is found by: the HMAC of the email without regard to case.
func (c *EmailCodec) Lookup(email string) []byte {
	mac := hmac.New(sha256.New, c.hmacKey)
	mac.Write([]byte(strings.ToLower(strings.TrimSpace(email))))

	return mac.Sum(nil)
}

// Seal returns the lookup of the email and the email sealed for its row; the lookup is the
// additional data, so a sealed email does not open in another user's row.
func (c *EmailCodec) Seal(email string) (lookup, sealed []byte, err error) {
	lookup = c.Lookup(email)

	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil { //coverage:ignore crypto/rand does not fail
		return nil, nil, err
	}

	return lookup, c.aead.Seal(nonce, nonce, []byte(strings.ToLower(strings.TrimSpace(email))), lookup), nil
}

// Open returns the email sealed in a row with the lookup.
func (c *EmailCodec) Open(sealed, lookup []byte) (string, error) {
	size := c.aead.NonceSize()
	if len(sealed) < size {
		return "", errors.New("the sealed email is damaged")
	}

	plain, err := c.aead.Open(nil, sealed[:size], sealed[size:], lookup)
	if err != nil {
		return "", errors.New("the sealed email does not open: another key or another row")
	}

	return string(plain), nil
}

// SealPlainEmails moves the emails stored in the clear before migration 6 into the sealed
// columns and clears them. The migrator runs it between migrations 6 and 7.
func SealPlainEmails(ctx context.Context, pool *pgxpool.Pool, codec *EmailCodec) (int, error) {
	rows, err := pool.Query(ctx, `SELECT id, email FROM users WHERE email IS NOT NULL`)
	if err != nil {
		return 0, err
	}

	type plain struct {
		id    int64
		email string
	}

	var users []plain

	for rows.Next() {
		var u plain
		if err := rows.Scan(&u.id, &u.email); err != nil { //coverage:ignore an id and a text column scan into an int64 and a string
			rows.Close()
			return 0, err
		}

		users = append(users, u)
	}

	rows.Close()

	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, u := range users {
		lookup, sealed, err := codec.Seal(u.email)
		if err != nil { //coverage:ignore Seal fails only on crypto/rand
			return 0, err
		}

		if _, err := pool.Exec(ctx, `UPDATE users SET email_hmac = $1, email_enc = $2, email = NULL WHERE id = $3`, lookup, sealed, u.id); err != nil {
			return 0, fmt.Errorf("seal the email of user %d: %w", u.id, err)
		}
	}

	return len(users), nil
}
