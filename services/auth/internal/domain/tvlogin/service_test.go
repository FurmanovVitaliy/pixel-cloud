package tvlogin

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

var errStore = errors.New("store is down")

// store keeps the tickets by device code; every code is taken when taken is set.
type store struct {
	tickets map[string]Ticket
	taken   bool

	saveErr, getErr error
}

func (s *store) SaveTvLogin(_ context.Context, ticket Ticket) error {
	if s.saveErr != nil {
		return s.saveErr
	}

	s.tickets[ticket.DeviceCode] = ticket

	return nil
}

func (s *store) TvLogin(_ context.Context, deviceCode string) (Ticket, error) {
	if s.getErr != nil {
		return Ticket{}, s.getErr
	}

	ticket, ok := s.tickets[deviceCode]
	if !ok {
		return Ticket{}, account.ErrSessionNotFound
	}

	return ticket, nil
}

func (s *store) TvLoginByUserCode(_ context.Context, userCode string) (Ticket, error) {
	if s.getErr != nil {
		return Ticket{}, s.getErr
	}

	if s.taken {
		return Ticket{}, nil
	}

	for code := range s.tickets {
		if s.tickets[code].UserCode == userCode {
			return s.tickets[code], nil
		}
	}

	return Ticket{}, account.ErrSessionNotFound
}

// apps knows the app 1.
type apps struct{}

func (apps) App(_ context.Context, id int32) (account.App, error) {
	if id != 1 {
		return account.App{}, errors.New("no such app")
	}

	return account.App{ID: 1}, nil
}

// access knows the tokens "alice" (1) and "bob" (2).
type access struct{}

func (access) Me(_ context.Context, accessToken, _ string) (account.User, error) {
	switch accessToken {
	case "alice":
		return account.User{ID: 1, Email: "alice@example.com"}, nil
	case "bob":
		return account.User{ID: 2, Email: "bob@example.com"}, nil
	}

	return account.User{}, account.ErrInvalidToken
}

// sessions opens a session per call, from the agent it is given; err fails it.
type sessions struct {
	agents []string
	err    error
}

func (s *sessions) Open(_ context.Context, _ account.User, _ int32, _, userAgent string) (account.LoginResponse, error) {
	if s.err != nil {
		return account.LoginResponse{}, s.err
	}

	s.agents = append(s.agents, userAgent)

	return account.LoginResponse{SessionID: "tv-session", AccessToken: "a", RefreshToken: "r"}, nil
}

func publicKey(t *testing.T) string {
	t.Helper()

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

type fixture struct {
	svc      *Service
	store    *store
	sessions *sessions
}

func newFixture() *fixture {
	f := &fixture{store: &store{tickets: map[string]Ticket{}}, sessions: &sessions{}}
	f.svc = New(slog.New(slog.DiscardHandler), f.store, apps{}, access{}, f.sessions)

	return f
}

// The whole sign-in: the TV's code, the phone's claim and finish, the TV's poll.
func TestSignIn(t *testing.T) {
	t.Parallel()

	f := newFixture()
	ctx := context.Background()
	key := publicKey(t)

	userCode, deviceCode, expires, err := f.svc.Start(ctx, 1, key, "203.0.113.5")
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(tvLoginTTL), expires, time.Minute)

	poll, err := f.svc.Poll(ctx, deviceCode)
	require.NoError(t, err)
	assert.Equal(t, "pending", poll.Status)

	// The phone types the code in any case, with a dash.
	typed := userCode[:4] + "-" + userCode[4:]
	_, gotKey, status, err := f.svc.Get(ctx, typed)
	require.NoError(t, err)
	assert.Equal(t, key, gotKey)
	assert.Equal(t, "pending", status)

	tvSession, _, err := f.svc.Claim(ctx, "alice", "s", typed)
	require.NoError(t, err)
	assert.Equal(t, "tv-session", tvSession)
	assert.Equal(t, []string{tvUserAgent}, f.sessions.agents, "the session is the TV's")

	again, _, err := f.svc.Claim(ctx, "alice", "s", typed)
	require.NoError(t, err)
	assert.Equal(t, tvSession, again, "the same account claims again and gets the same session")

	_, _, err = f.svc.Claim(ctx, "bob", "s", typed)
	require.ErrorIs(t, err, ErrClaimed)

	_, _, status, err = f.svc.Get(ctx, typed)
	require.NoError(t, err)
	assert.Equal(t, "claimed", status)

	require.ErrorIs(t, f.svc.Finish(ctx, "bob", "s", typed, "device"), ErrClaimed)
	require.NoError(t, f.svc.Finish(ctx, "alice", "s", typed, "device"))
	require.NoError(t, f.svc.Finish(ctx, "alice", "s", typed, "device"), "the same finish again")
	require.ErrorIs(t, f.svc.Finish(ctx, "alice", "s", typed, "other"), ErrClaimed)

	poll, err = f.svc.Poll(ctx, deviceCode)
	require.NoError(t, err)
	assert.Equal(t, PollResult{
		Status: "approved", SessionID: "tv-session", Email: "alice@example.com", DeviceID: "device",
		AccessToken: "a", RefreshToken: "r",
	}, poll)

	_, _, status, err = f.svc.Get(ctx, typed)
	require.NoError(t, err)
	assert.Equal(t, "approved", status)
}

func TestStart_Refusals(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	f := newFixture()

	for _, key := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		_, _, _, err := f.svc.Start(ctx, 1, key, "")
		require.ErrorIs(t, err, ErrKey)
	}

	_, _, _, err := f.svc.Start(ctx, 9, publicKey(t), "")
	require.Error(t, err, "an unknown app")

	f.store.saveErr = errStore
	_, _, _, err = f.svc.Start(ctx, 1, publicKey(t), "")
	require.ErrorIs(t, err, errStore)

	f.store.getErr = errStore
	_, _, _, err = f.svc.Start(ctx, 1, publicKey(t), "")
	require.ErrorIs(t, err, errStore)

	f = newFixture()
	f.store.taken = true
	_, _, _, err = f.svc.Start(ctx, 1, publicKey(t), "")
	require.ErrorContains(t, err, "no free code")
}

func TestClaimAndFinish_Refusals(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	f := newFixture()
	userCode, _, _, err := f.svc.Start(ctx, 1, publicKey(t), "")
	require.NoError(t, err)

	_, _, err = f.svc.Claim(ctx, "nobody", "s", userCode)
	require.ErrorIs(t, err, account.ErrInvalidToken)
	_, _, err = f.svc.Claim(ctx, "alice", "s", "ABCDEFGH")
	require.ErrorIs(t, err, ErrNotFound, "a code of no ticket")
	_, _, err = f.svc.Claim(ctx, "alice", "s", "O0O0O0O0")
	require.ErrorIs(t, err, ErrNotFound, "characters the alphabet leaves out")
	require.ErrorIs(t, f.svc.Finish(ctx, "nobody", "s", userCode, "d"), account.ErrInvalidToken)
	require.ErrorIs(t, f.svc.Finish(ctx, "alice", "s", "bad", "d"), ErrNotFound)
	require.ErrorIs(t, f.svc.Finish(ctx, "alice", "s", userCode, "d"), ErrNotFound, "not claimed yet")

	f.sessions.err = errStore
	_, _, err = f.svc.Claim(ctx, "alice", "s", userCode)
	require.ErrorIs(t, err, errStore)

	f.sessions.err = nil
	f.store.saveErr = errStore
	_, _, err = f.svc.Claim(ctx, "alice", "s", userCode)
	require.ErrorIs(t, err, errStore)

	f.store.saveErr = nil
	_, _, err = f.svc.Claim(ctx, "alice", "s", userCode)
	require.NoError(t, err)

	f.store.saveErr = errStore
	require.ErrorIs(t, f.svc.Finish(ctx, "alice", "s", userCode, "d"), errStore)

	f.store.getErr = errStore
	_, _, _, err = f.svc.Get(ctx, userCode)
	require.ErrorIs(t, err, errStore)
}

func TestPoll_Refusals(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	f := newFixture()

	for _, code := range []string{"short", "has spaces in it!!!!", string(make([]byte, 129))} {
		_, err := f.svc.Poll(ctx, code)
		require.ErrorIs(t, err, ErrNotFound, code)
	}

	_, err := f.svc.Poll(ctx, "an-unknown-device-code")
	require.ErrorIs(t, err, ErrNotFound)

	f.store.getErr = errStore
	_, err = f.svc.Poll(ctx, "an-unknown-device-code")
	require.ErrorIs(t, err, errStore)
}
