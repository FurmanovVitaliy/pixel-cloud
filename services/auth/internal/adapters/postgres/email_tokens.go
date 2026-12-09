package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/mailing"
	"github.com/jackc/pgx/v5"
)

// The codes and links emailed to the players. The newest token of a kind is the one that
// works; the older rows stay a day only to count the emails sent.

// AddEmailToken keeps the hash of a new code or link, and forgets the rows older than a day.
func (s *Storage) AddEmailToken(ctx context.Context, userID int64, kind string, hash []byte, expiresAt time.Time) error {
	if _, err := s.client.Exec(ctx, `DELETE FROM email_tokens WHERE created_at < now() - interval '1 day'`); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	if _, err := s.client.Exec(ctx,
		`INSERT INTO email_tokens (user_id, kind, hash, expires_at) VALUES ($1, $2, $3, $4)`,
		userID, kind, hash, expiresAt); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// AddEmailTokenWithinLimit keeps the hash only when fewer than limit tokens of the kind were
// saved since then, under a per-user transaction lock so concurrent auth instances cannot exceed limit.
func (s *Storage) AddEmailTokenWithinLimit(ctx context.Context, userID int64, kind string, hash []byte, expiresAt, since time.Time, limit int) (added bool, err error) {
	tx, err := s.client.Begin(ctx)
	if err != nil {
		return false, apperror.Wrap(err, account.ErrInternal)
	}
	defer func() {
		if err != nil || !added {
			_ = tx.Rollback(ctx)
		}
	}()

	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, userID); err != nil { //coverage:ignore advisory lock fails only when the connection is gone, already caught by Begin
		return false, apperror.Wrap(err, account.ErrInternal)
	}

	if _, err = tx.Exec(ctx, `DELETE FROM email_tokens WHERE created_at < now() - interval '1 day'`); err != nil {
		return false, apperror.Wrap(err, account.ErrInternal)
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO email_tokens (user_id, kind, hash, expires_at)
		 SELECT $1, $2, $3, $4
		 WHERE (SELECT count(*) FROM email_tokens WHERE user_id = $1 AND kind = $2 AND created_at >= $5) < $6`,
		userID, kind, hash, expiresAt, since, limit)
	if err != nil { //coverage:ignore table absence is already caught by DELETE above
		return false, apperror.Wrap(err, account.ErrInternal)
	}

	if err = tx.Commit(ctx); err != nil { //coverage:ignore no deferred constraints on email_tokens
		return false, apperror.Wrap(err, account.ErrInternal)
	}

	added = tag.RowsAffected() > 0

	return added, nil
}

// LastEmailToken is the newest token of the kind; ErrTokenNotFound when none was sent.
func (s *Storage) LastEmailToken(ctx context.Context, userID int64, kind string) (mailing.Token, error) {
	token := mailing.Token{UserID: userID}

	err := s.client.QueryRow(ctx,
		`SELECT hash, created_at, expires_at, attempts FROM email_tokens
		 WHERE user_id = $1 AND kind = $2 ORDER BY id DESC LIMIT 1`,
		userID, kind).Scan(&token.Hash, &token.CreatedAt, &token.ExpiresAt, &token.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return mailing.Token{}, account.ErrTokenNotFound
	}

	if err != nil {
		return mailing.Token{}, apperror.Wrap(err, account.ErrInternal)
	}

	return token, nil
}

// CountEmailTokensSince counts the tokens of the kind sent since then.
func (s *Storage) CountEmailTokensSince(ctx context.Context, userID int64, kind string, since time.Time) (int, error) {
	var n int
	if err := s.client.QueryRow(ctx,
		`SELECT count(*) FROM email_tokens WHERE user_id = $1 AND kind = $2 AND created_at >= $3`,
		userID, kind, since).Scan(&n); err != nil {
		return 0, apperror.Wrap(err, account.ErrInternal)
	}

	return n, nil
}

// TakeEmailTokenAttempt counts a try at the newest token of the kind and gives it, in one
// statement, so parallel tries cannot pass the limit; ErrTokenNotFound when there is none or its
// tries are spent.
func (s *Storage) TakeEmailTokenAttempt(ctx context.Context, userID int64, kind string, maxAttempts int) (mailing.Token, error) {
	token := mailing.Token{UserID: userID}

	err := s.client.QueryRow(ctx,
		`UPDATE email_tokens SET attempts = attempts + 1 WHERE id =
		 (SELECT max(id) FROM email_tokens WHERE user_id = $1 AND kind = $2) AND attempts < $3
		 RETURNING hash, created_at, expires_at, attempts`,
		userID, kind, maxAttempts).Scan(&token.Hash, &token.CreatedAt, &token.ExpiresAt, &token.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return mailing.Token{}, account.ErrTokenNotFound
	}

	if err != nil {
		return mailing.Token{}, apperror.Wrap(err, account.ErrInternal)
	}

	return token, nil
}

// DeleteEmailTokens forgets the user's tokens of the kind: one was used.
func (s *Storage) DeleteEmailTokens(ctx context.Context, userID int64, kind string) error {
	if _, err := s.client.Exec(ctx, `DELETE FROM email_tokens WHERE user_id = $1 AND kind = $2`, userID, kind); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// SetEmailVerified marks the user's email confirmed.
func (s *Storage) SetEmailVerified(ctx context.Context, userID int64) error {
	tag, err := s.client.Exec(ctx, `UPDATE users SET email_verified_at = now() WHERE id = $1`, userID)
	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	if tag.RowsAffected() == 0 {
		return account.ErrUserNotFound
	}

	return nil
}
