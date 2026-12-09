package mailing

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// A new account confirms its email with an emailed code. Only accounts with a password of their
// own ("local") take part: OAuth and Steam accounts count as confirmed.

// SendVerification sends the logged-in player a new code.
func (s *Service) SendVerification(ctx context.Context, accessToken, sessionID string) error {
	user, err := s.access.Me(ctx, accessToken, sessionID)
	if err != nil {
		return err
	}

	if s.confirmed(user) {
		return nil
	}

	return s.sendVerification(ctx, user)
}

// VerifyEmail confirms the logged-in player's email with the code from the newest email.
func (s *Service) VerifyEmail(ctx context.Context, accessToken, sessionID, code string) error {
	user, err := s.access.Me(ctx, accessToken, sessionID)
	if err != nil {
		return err
	}

	if s.confirmed(user) {
		return nil
	}

	if err := s.takeCode(ctx, user.ID, TokenVerify, code); err != nil {
		return err
	}

	if err := s.codes.SetEmailVerified(ctx, user.ID); err != nil {
		return err
	}

	return s.codes.DeleteEmailTokens(ctx, user.ID, TokenVerify)
}

// Registered sends a new account its code; a failure only leaves "send again" to the player.
func (s *Service) Registered(ctx context.Context, email string) {
	if s.sender == nil {
		return
	}

	user, err := s.users.UserByEmail(ctx, email)
	if err == nil {
		err = s.sendVerification(ctx, user)
	}

	if err != nil {
		s.log.ErrorContext(ctx, "failed to send the code to a new account", slog.Any("error", err))
	}
}

// sendVerification sends a code unless the limits stop it (ErrTooSoon).
func (s *Service) sendVerification(ctx context.Context, user account.User) error {
	now := s.now()

	if last, err := s.codes.LastEmailToken(ctx, user.ID, TokenVerify); err == nil && now.Sub(last.CreatedAt) < codeResendAfter {
		return ErrTooSoon
	} else if err != nil && !errors.Is(err, account.ErrTokenNotFound) {
		return err
	}

	sent, err := s.codes.CountEmailTokensSince(ctx, user.ID, TokenVerify, now.Add(-time.Hour))
	if err != nil {
		return err
	}

	if sent >= codesPerHour {
		return ErrTooSoon
	}

	code, err := s.newCode(ctx, user.ID, TokenVerify, 6, now)
	if err != nil {
		return err
	}

	return s.sender.Send(ctx, user.Email, verifyCodeMessage(code))
}

// newCode keeps the hash of a new code of the digits and gives the code.
func (s *Service) newCode(ctx context.Context, userID int64, kind string, digits int, now time.Time) (string, error) {
	code, hash, err := generateCode(digits)
	if err != nil { //coverage:ignore crypto/rand and bcrypt do not fail on 6-8 digit codes
		return "", err
	}

	if err := s.codes.AddEmailToken(ctx, userID, kind, hash, now.Add(codeTTL)); err != nil {
		return "", err
	}

	return code, nil
}

// newCodeWithinLimit keeps the hash only when fewer than limit codes were saved since then.
func (s *Service) newCodeWithinLimit(ctx context.Context, userID int64, kind string, digits int, now, since time.Time, limit int) (string, bool, error) {
	code, hash, err := generateCode(digits)
	if err != nil { //coverage:ignore crypto/rand and bcrypt do not fail on 6-8 digit codes
		return "", false, err
	}

	added, err := s.codes.AddEmailTokenWithinLimit(ctx, userID, kind, hash, now.Add(codeTTL), since, limit)
	if err != nil {
		return "", false, err
	}

	return code, added, nil
}

func generateCode(digits int) (string, []byte, error) {
	n, err := rand.Int(rand.Reader, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil))
	if err != nil { //coverage:ignore crypto/rand does not fail
		return "", nil, err
	}

	code := fmt.Sprintf("%0*d", digits, n)

	hash, err := account.HashPassword(code)
	if err != nil { //coverage:ignore bcrypt fails only on a value over 72 bytes
		return "", nil, err
	}

	return code, []byte(hash), nil
}

// takeCode spends a try of the newest code of the kind and tells whether the code is it.
func (s *Service) takeCode(ctx context.Context, userID int64, kind, code string) error {
	// The try is spent before the code is compared: parallel tries cannot pass the limit.
	last, err := s.codes.TakeEmailTokenAttempt(ctx, userID, kind, codeTries)
	if errors.Is(err, account.ErrTokenNotFound) {
		account.SpendCompare(code)
		return ErrBadCode
	}

	if err != nil {
		return err
	}

	if account.ComparePassword(last.Hash, code) != nil || !s.now().Before(last.ExpiresAt) {
		return ErrBadCode
	}

	return nil
}
