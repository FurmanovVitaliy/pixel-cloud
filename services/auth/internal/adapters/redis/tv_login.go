package redis

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/tvlogin"
)

// The device code is the secret the TV polls with. The short code only points at it, so the
// phone never learns the device code.

func tvLoginKey(deviceCode string) string { return "tv_login:" + deviceCode }

func tvLoginCodeKey(userCode string) string { return "tv_login_code:" + userCode }

// SaveTvLogin writes the ticket and the short-code index, both until the ticket's own expiry,
// so a confirm does not stretch the code.
func (s *Storage) SaveTvLogin(ctx context.Context, ticket tvlogin.Ticket) error {
	const op = "redis.Storage.SaveTvLogin"

	ttl := time.Until(ticket.ExpiresAt)
	if ttl <= 0 {
		return account.ErrSessionNotFound
	}

	// The ticket keeps the TV's tokens until its poll takes them: they are meant to be in it.
	data, err := json.Marshal(ticket) //nolint:gosec // G117: the tokens are the ticket's content
	if err != nil {                   //coverage:ignore a struct of strings, numbers and times always marshals
		return apperror.Wrap(err, account.ErrInternal)
	}

	if err = s.client.Set(ctx, tvLoginKey(ticket.DeviceCode), data, ttl); err != nil {
		slog.ErrorContext(ctx, "failed to save a TV sign-in", slog.String("operation", op), slog.Any("error", err))
		return apperror.Wrap(err, account.ErrInternal)
	}

	if err = s.client.Set(ctx, tvLoginCodeKey(ticket.UserCode), ticket.DeviceCode, ttl); err != nil {
		slog.ErrorContext(ctx, "failed to save a TV sign-in code", slog.String("operation", op), slog.Any("error", err))
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// TvLogin returns the ticket of a device code.
func (s *Storage) TvLogin(ctx context.Context, deviceCode string) (tvlogin.Ticket, error) {
	value, err := s.client.Get(ctx, tvLoginKey(deviceCode))
	if errors.Is(err, redisClient.Nil) {
		return tvlogin.Ticket{}, account.ErrSessionNotFound
	}

	if err != nil {
		return tvlogin.Ticket{}, apperror.Wrap(err, account.ErrInternal)
	}

	return decodeTvLogin(value)
}

// TvLoginByUserCode returns the ticket the short code points at.
func (s *Storage) TvLoginByUserCode(ctx context.Context, userCode string) (tvlogin.Ticket, error) {
	deviceCode, err := s.client.Get(ctx, tvLoginCodeKey(userCode))
	if errors.Is(err, redisClient.Nil) {
		return tvlogin.Ticket{}, account.ErrSessionNotFound
	}

	if err != nil {
		return tvlogin.Ticket{}, apperror.Wrap(err, account.ErrInternal)
	}

	ticket, err := s.TvLogin(ctx, deviceCode)
	if err != nil {
		return tvlogin.Ticket{}, err
	}

	if ticket.UserCode != userCode {
		return tvlogin.Ticket{}, account.ErrSessionNotFound
	}

	return ticket, nil
}

func decodeTvLogin(value string) (tvlogin.Ticket, error) {
	var ticket tvlogin.Ticket
	if err := json.Unmarshal([]byte(value), &ticket); err != nil {
		return tvlogin.Ticket{}, apperror.Wrap(err, account.ErrInternal)
	}

	if !ticket.ExpiresAt.IsZero() && time.Now().After(ticket.ExpiresAt) {
		return tvlogin.Ticket{}, account.ErrSessionNotFound
	}

	return ticket, nil
}
