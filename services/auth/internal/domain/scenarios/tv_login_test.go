package scenarios_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cityOf map[string]string

func (c cityOf) Place(ip string) (string, string) { return "", c[ip] }

func tvKey(t *testing.T) string {
	t.Helper()

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

func TestTvLogin_PhoneConfirmsAndTheTVKeepsTheTokens(t *testing.T) {
	t.Parallel()

	svc, users, sessions := newService(t)
	svc.WithCities(cityOf{"203.0.113.8": "TV", "198.51.100.1": "Phone"})

	userCode, deviceCode, _, err := svc.StartTvLogin(context.Background(), testApp.ID, tvKey(t), "203.0.113.8")
	require.NoError(t, err)
	assert.Len(t, userCode, 8)
	assert.NotContains(t, userCode, "-")

	shown, publicKey, status, err := svc.GetTvLogin(context.Background(), userCode[:4]+"-"+userCode[4:])
	require.NoError(t, err)
	assert.Equal(t, userCode, shown)
	assert.NotEmpty(t, publicKey)
	assert.Equal(t, "pending", status)

	pending, err := svc.PollTvLogin(context.Background(), deviceCode)
	require.NoError(t, err)
	assert.Equal(t, "pending", pending.Status)
	assert.Empty(t, pending.AccessToken, "a poll before the phone finishes carries no tokens")

	_, resp, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "198.51.100.1", "phone")
	require.NoError(t, err)

	tvSession, _, err := svc.ClaimTvLogin(context.Background(), resp.AccessToken, resp.SessionID, userCode)
	require.NoError(t, err)

	again, _, err := svc.ClaimTvLogin(context.Background(), resp.AccessToken, resp.SessionID, userCode)
	require.NoError(t, err)
	assert.Equal(t, tvSession, again, "the same account confirms twice as one sign-in")

	tv := sessions.sessions[tvSession]
	assert.Equal(t, "PixelCloud TV app", tv.Device)
	assert.Equal(t, "TV", tv.Country, "the session is placed from the TV, which started the code")

	_, _, status, err = svc.GetTvLogin(context.Background(), userCode)
	require.NoError(t, err)
	assert.Equal(t, "claimed", status)

	users.users["bob@example.com"] = account.User{ID: 2, Email: "bob@example.com", Username: "bob"}
	sessions.sessions["bob-session"] = account.Session{ID: "bob-session", UserID: 2, AppID: testApp.ID}
	_, _, err = svc.ClaimTvLogin(context.Background(), sessionToken(t, 2, "bob-session"), "bob-session", userCode)
	require.ErrorIs(t, err, ErrTvLoginClaimed)

	still, err := svc.PollTvLogin(context.Background(), deviceCode)
	require.NoError(t, err)
	assert.Equal(t, "pending", still.Status)
	assert.Empty(t, still.AccessToken)

	require.NoError(t, svc.FinishTvLogin(context.Background(), resp.AccessToken, resp.SessionID, userCode, "device-1"))
	require.NoError(t, svc.FinishTvLogin(context.Background(), resp.AccessToken, resp.SessionID, userCode, "device-1"))

	approved, err := svc.PollTvLogin(context.Background(), deviceCode)
	require.NoError(t, err)
	assert.Equal(t, "approved", approved.Status)
	assert.Equal(t, tvSession, approved.SessionID)
	assert.Equal(t, "alice@example.com", approved.Email)
	assert.Equal(t, "device-1", approved.DeviceID)
	assert.NotEmpty(t, approved.AccessToken)
	assert.NotEmpty(t, approved.RefreshToken)

	retry, err := svc.PollTvLogin(context.Background(), deviceCode)
	require.NoError(t, err)
	assert.Equal(t, approved.AccessToken, retry.AccessToken, "a lost answer can be polled again")
}

func TestTvLogin_WithoutSavesLeavesTheDeviceEmpty(t *testing.T) {
	t.Parallel()

	svc, _, _ := newService(t)
	userCode, deviceCode, _, err := svc.StartTvLogin(context.Background(), testApp.ID, tvKey(t), "203.0.113.8")
	require.NoError(t, err)

	_, resp, err := svc.Login(context.Background(), "alice@example.com", "right-password", testApp.ID, "203.0.113.4", "phone")
	require.NoError(t, err)
	_, _, err = svc.ClaimTvLogin(context.Background(), resp.AccessToken, resp.SessionID, userCode)
	require.NoError(t, err)
	require.NoError(t, svc.FinishTvLogin(context.Background(), resp.AccessToken, resp.SessionID, userCode, ""))

	poll, err := svc.PollTvLogin(context.Background(), deviceCode)
	require.NoError(t, err)
	assert.Equal(t, "approved", poll.Status)
	assert.Empty(t, poll.DeviceID)
	assert.NotEmpty(t, poll.AccessToken)
}

func TestTvLogin_UnknownCodeAndBadKey(t *testing.T) {
	t.Parallel()

	svc, _, _ := newService(t)

	_, _, _, err := svc.GetTvLogin(context.Background(), "NO-SUCH")
	require.ErrorIs(t, err, ErrTvLoginNotFound)

	_, err = svc.PollTvLogin(context.Background(), "not-a-real-device-code")
	require.ErrorIs(t, err, ErrTvLoginNotFound)

	_, _, _, err = svc.StartTvLogin(context.Background(), testApp.ID, base64.StdEncoding.EncodeToString([]byte("nope")), "203.0.113.4")
	require.ErrorIs(t, err, ErrTvLoginKey)

	_, _, _, err = svc.StartTvLogin(context.Background(), 99, tvKey(t), "203.0.113.4")
	assert.ErrorIs(t, err, ErrAppNotFound)
}
