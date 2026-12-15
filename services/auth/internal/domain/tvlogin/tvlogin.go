package tvlogin

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// How long a TV sign-in code works. The poll keeps returning the tokens until then,
// so a dropped answer does not burn the sign-in.
const tvLoginTTL = 5 * time.Minute

// tvUserAgent is what the TV session is named from. The phone confirms the code, but the
// session belongs to the TV (sessions name it "PixelCloud TV app").
const tvUserAgent = "PixelCloudTV/1 (Android TV)"

// tvAlphabet skips the characters a screen and a glance confuse.
const tvAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

const tvUserCodeLen = 8

// Errors of a TV sign-in.
var (
	ErrNotFound = apperror.New("auth-service", "AS-024", "the TV sign-in code is unknown or has expired")
	ErrClaimed  = apperror.New("auth-service", "AS-025", "this TV sign-in was confirmed by another account")
	ErrKey      = apperror.New("auth-service", "AS-026", "the TV key is not a P-256 public key")
)

// Start opens a code the TV shows. clientIP is the TV's address, kept on the ticket
// so the session created later is placed from the TV, not from the phone that confirms.
func (s *Service) Start(ctx context.Context, appID int32, publicKey, clientIP string) (userCode, deviceCode string, expiresAt time.Time, err error) {
	const op = "tvlogin.Start"

	if _, keyErr := tvPublicKey(publicKey); keyErr != nil {
		return "", "", time.Time{}, ErrKey
	}

	if _, appErr := s.apps.App(ctx, appID); appErr != nil {
		return "", "", time.Time{}, appErr
	}

	expiresAt = time.Now().Add(tvLoginTTL)

	for range 5 {
		userCode, err = randomUserCode()
		if err != nil { //coverage:ignore crypto/rand does not fail
			return "", "", time.Time{}, fmt.Errorf("%s: %w", op, err)
		}

		deviceCode, err = randomDeviceCode()
		if err != nil { //coverage:ignore crypto/rand does not fail
			return "", "", time.Time{}, fmt.Errorf("%s: %w", op, err)
		}

		// A code already in use belongs to another TV. Eight characters make this rare;
		// the next try picks another.
		_, lookupErr := s.store.TvLoginByUserCode(ctx, userCode)
		if lookupErr == nil {
			continue
		}

		if !errors.Is(lookupErr, account.ErrSessionNotFound) {
			return "", "", time.Time{}, fmt.Errorf("%s: %w", op, lookupErr)
		}

		ticket := Ticket{
			AppID: appID, PublicKey: publicKey, UserCode: userCode, DeviceCode: deviceCode,
			ClientIP: clientIP, ExpiresAt: expiresAt,
		}
		if saveErr := s.store.SaveTvLogin(ctx, ticket); saveErr != nil {
			return "", "", time.Time{}, fmt.Errorf("%s: %w", op, saveErr)
		}

		return userCode, deviceCode, expiresAt, nil
	}

	return "", "", time.Time{}, fmt.Errorf("%s: no free code", op)
}

// Get is the public half of a code: what the phone shows and the key it wraps for.
// The device code and the tokens are not part of it.
func (s *Service) Get(ctx context.Context, code string) (userCode, publicKey, status string, err error) {
	ticket, err := s.byUserCode(ctx, code)
	if err != nil {
		return "", "", "", err
	}

	return ticket.UserCode, ticket.PublicKey, tvStatus(ticket), nil
}

// Claim opens the TV's session for the phone's account. The same account may confirm
// twice and gets the same session; another account does not. Tokens stay on the ticket.
func (s *Service) Claim(ctx context.Context, accessToken, sessionID, code string) (tvSessionID, publicKey string, err error) {
	const op = "tvlogin.Claim"

	log := s.log.With(slog.String("op", op))

	user, err := s.access.Me(ctx, accessToken, sessionID)
	if err != nil {
		return "", "", err
	}

	ticket, err := s.byUserCode(ctx, code)
	if err != nil {
		return "", "", err
	}

	if ticket.UserID != 0 {
		if ticket.UserID == user.ID {
			return ticket.SessionID, ticket.PublicKey, nil
		}

		return "", "", ErrClaimed
	}

	resp, err := s.sessions.Open(ctx, user, ticket.AppID, ticket.ClientIP, tvUserAgent)
	if err != nil {
		log.ErrorContext(ctx, "failed to open the TV session", slog.Any("error", err))
		return "", "", err
	}

	ticket.UserID = user.ID
	ticket.SessionID = resp.SessionID
	ticket.Email = user.Email
	ticket.AccessToken = resp.AccessToken
	ticket.RefreshToken = resp.RefreshToken
	ticket.AccessExpires = resp.AccessTokenExpiresAt
	ticket.RefreshExpires = resp.RefreshTokenExpiresAt

	if err = s.store.SaveTvLogin(ctx, ticket); err != nil {
		return "", "", fmt.Errorf("%s: %w", op, err)
	}

	return resp.SessionID, ticket.PublicKey, nil
}

// Finish lets the poll hand the tokens over. deviceID is the TV's key on the hub, or
// empty when the player signed in without saves. Only the account that claimed may finish,
// and a second finish with the same device id is the same sign-in.
func (s *Service) Finish(ctx context.Context, accessToken, sessionID, code, deviceID string) error {
	const op = "tvlogin.Finish"

	user, err := s.access.Me(ctx, accessToken, sessionID)
	if err != nil {
		return err
	}

	ticket, err := s.byUserCode(ctx, code)
	if err != nil {
		return err
	}

	if ticket.UserID == 0 || ticket.UserID != user.ID {
		if ticket.UserID != 0 {
			return ErrClaimed
		}

		return ErrNotFound
	}

	if ticket.Ready {
		if ticket.DeviceID == deviceID {
			return nil
		}

		return ErrClaimed
	}

	ticket.DeviceID = deviceID
	ticket.Ready = true

	if err = s.store.SaveTvLogin(ctx, ticket); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}

	return nil
}

// Poll is the TV. Pending until Finish; after that the tokens come back on
// every poll until the ticket expires.
func (s *Service) Poll(ctx context.Context, deviceCode string) (PollResult, error) {
	if !validDeviceCode(deviceCode) {
		return PollResult{}, ErrNotFound
	}

	ticket, err := s.store.TvLogin(ctx, deviceCode)
	if errors.Is(err, account.ErrSessionNotFound) {
		return PollResult{}, ErrNotFound
	}

	if err != nil {
		return PollResult{}, fmt.Errorf("tvlogin.Poll: %w", err)
	}

	if !ticket.Ready {
		return PollResult{Status: "pending"}, nil
	}

	return PollResult{
		Status: "approved", SessionID: ticket.SessionID, Email: ticket.Email, DeviceID: ticket.DeviceID,
		AccessToken: ticket.AccessToken, RefreshToken: ticket.RefreshToken,
		AccessExpires: ticket.AccessExpires, RefreshExpires: ticket.RefreshExpires,
	}, nil
}

func (s *Service) byUserCode(ctx context.Context, code string) (Ticket, error) {
	userCode, ok := normalizeTvCode(code)
	if !ok {
		return Ticket{}, ErrNotFound
	}

	ticket, err := s.store.TvLoginByUserCode(ctx, userCode)
	if errors.Is(err, account.ErrSessionNotFound) {
		return Ticket{}, ErrNotFound
	}

	if err != nil {
		return Ticket{}, fmt.Errorf("tvlogin.tvByUserCode: %w", err)
	}

	return ticket, nil
}

func tvStatus(ticket Ticket) string {
	switch {
	case ticket.Ready:
		return "approved"
	case ticket.UserID != 0:
		return "claimed"
	default:
		return "pending"
	}
}

// tvPublicKey accepts the standard base64 of an uncompressed P-256 point, which is what the
// TV and the browser both use for a device key.
func tvPublicKey(encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}

	if _, err = ecdh.P256().NewPublicKey(raw); err != nil {
		return nil, err
	}

	return raw, nil
}

func normalizeTvCode(code string) (string, bool) {
	var b strings.Builder

	for _, r := range code {
		switch {
		case r == '-' || r == ' ' || r == '\t':
			continue
		case r >= 'a' && r <= 'z':
			r = r - 'a' + 'A'
		}

		if !strings.ContainsRune(tvAlphabet, r) {
			return "", false
		}

		b.WriteRune(r)
	}

	if b.Len() != tvUserCodeLen {
		return "", false
	}

	return b.String(), true
}

func validDeviceCode(code string) bool {
	if len(code) < 16 || len(code) > 128 {
		return false
	}

	for _, r := range code {
		ok := (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if !ok {
			return false
		}
	}

	return true
}

func randomUserCode() (string, error) {
	var raw [tvUserCodeLen]byte
	if _, err := rand.Read(raw[:]); err != nil { //coverage:ignore crypto/rand does not fail
		return "", err
	}

	out := make([]byte, tvUserCodeLen)
	for i, v := range raw {
		out[i] = tvAlphabet[int(v)%len(tvAlphabet)]
	}

	return string(out), nil
}

func randomDeviceCode() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil { //coverage:ignore crypto/rand does not fail
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}
