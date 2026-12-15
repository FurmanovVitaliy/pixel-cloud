package token_test

import (
	"testing"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSecret = "test-secret-key"

var accessInput = struct {
	uid   int64
	aid   int32
	sid   string
	email string
	role  int32
}{
	uid:   42,
	aid:   7,
	sid:   "session-abc",
	email: "user@example.com",
	role:  3,
}

var refreshInput = struct {
	uid int64
	aid int32
	sid string
}{
	uid: 42,
	aid: 7,
	sid: "session-abc",
}

func TestCreateAndVerifyAccessTokenRoundTrip(t *testing.T) {
	t.Parallel()

	const duration = time.Hour

	start := time.Now()

	tokenStr, createdClaims, err := token.CreateAccessToken(accessInput.uid, accessInput.aid, accessInput.sid, accessInput.email, accessInput.role, duration, testSecret)
	require.NoError(t, err)
	require.NotEmpty(t, tokenStr)
	require.NotNil(t, createdClaims)

	verified, err := token.VerifyAccessToken(tokenStr, testSecret)
	require.NoError(t, err)
	require.NotNil(t, verified)

	assert.Equal(t, accessInput.uid, verified.UID)
	assert.Equal(t, accessInput.aid, verified.AID)
	assert.Equal(t, accessInput.role, verified.Role)
	assert.Equal(t, accessInput.sid, verified.SID)
	assert.Equal(t, createdClaims.ID, verified.ID)

	// ID must be a valid UUID string.
	_, err = uuid.Parse(verified.ID)
	require.NoError(t, err)

	// ExpiresAt ≈ now + duration.
	wantExp := start.Add(duration)

	require.NotNil(t, verified.ExpiresAt)
	assert.InDelta(t, float64(wantExp.Unix()), float64(verified.ExpiresAt.Unix()), 2)
}

func TestVerifyAccessTokenWrongSecret(t *testing.T) {
	t.Parallel()

	tokenStr, _, err := token.CreateAccessToken(accessInput.uid, accessInput.aid, accessInput.sid, accessInput.email, accessInput.role, time.Hour, testSecret)
	require.NoError(t, err)

	claims, err := token.VerifyAccessToken(tokenStr, "another-secret")
	require.Error(t, err)
	assert.Nil(t, claims)
}

func TestVerifyAccessTokenExpired(t *testing.T) {
	t.Parallel()

	tokenStr, _, err := token.CreateAccessToken(accessInput.uid, accessInput.aid, accessInput.sid, accessInput.email, accessInput.role, -time.Hour, testSecret)
	require.NoError(t, err)

	claims, err := token.VerifyAccessToken(tokenStr, testSecret)
	require.Error(t, err)
	assert.Nil(t, claims)
}

func TestCreateAndVerifyRefreshTokenRoundTrip(t *testing.T) {
	t.Parallel()

	const duration = 24 * time.Hour

	start := time.Now()

	tokenStr, createdClaims, err := token.CreateRefreshToken(refreshInput.uid, refreshInput.aid, refreshInput.sid, duration, testSecret)
	require.NoError(t, err)
	require.NotEmpty(t, tokenStr)
	require.NotNil(t, createdClaims)

	verified, err := token.VerifyRefreshToken(tokenStr, testSecret)
	require.NoError(t, err)
	require.NotNil(t, verified)

	assert.Equal(t, refreshInput.uid, verified.UID)
	assert.Equal(t, refreshInput.aid, verified.AID)
	assert.Equal(t, refreshInput.sid, verified.SID)
	assert.Equal(t, refreshInput.sid, verified.Subject)
	assert.Equal(t, createdClaims.ID, verified.ID)

	_, err = uuid.Parse(verified.ID)
	require.NoError(t, err)

	wantExp := start.Add(duration)

	require.NotNil(t, verified.ExpiresAt)
	assert.InDelta(t, float64(wantExp.Unix()), float64(verified.ExpiresAt.Unix()), 2)
}

func TestVerifyRefreshTokenWrongSecret(t *testing.T) {
	t.Parallel()

	tokenStr, _, err := token.CreateRefreshToken(refreshInput.uid, refreshInput.aid, refreshInput.sid, 24*time.Hour, testSecret)
	require.NoError(t, err)

	claims, err := token.VerifyRefreshToken(tokenStr, "another-secret")
	require.Error(t, err)
	assert.Nil(t, claims)
}

func TestVerifyRefreshTokenExpired(t *testing.T) {
	t.Parallel()

	tokenStr, _, err := token.CreateRefreshToken(refreshInput.uid, refreshInput.aid, refreshInput.sid, -time.Hour, testSecret)
	require.NoError(t, err)

	claims, err := token.VerifyRefreshToken(tokenStr, testSecret)
	require.Error(t, err)
	assert.Nil(t, claims)
}

func TestExtractUnverifiedClaims(t *testing.T) {
	t.Run("access token", func(t *testing.T) {
		t.Parallel()

		tokenStr, _, err := token.CreateAccessToken(accessInput.uid, accessInput.aid, accessInput.sid, accessInput.email, accessInput.role, time.Hour, testSecret)
		require.NoError(t, err)

		claims, err := token.ExtractUnverifiedAccessTokenClaims(tokenStr)
		require.NoError(t, err)
		require.NotNil(t, claims)

		assert.Equal(t, accessInput.uid, claims.UID)
		assert.Equal(t, accessInput.aid, claims.AID)
		assert.Equal(t, accessInput.role, claims.Role)
		assert.Equal(t, accessInput.sid, claims.SID)
		_, err = uuid.Parse(claims.ID)
		require.NoError(t, err)
	})

	t.Run("refresh token", func(t *testing.T) {
		t.Parallel()

		tokenStr, _, err := token.CreateRefreshToken(refreshInput.uid, refreshInput.aid, refreshInput.sid, 24*time.Hour, testSecret)
		require.NoError(t, err)

		claims, err := token.ExtractUnverifiedRefreshTokenClaims(tokenStr)
		require.NoError(t, err)
		require.NotNil(t, claims)

		assert.Equal(t, refreshInput.uid, claims.UID)
		assert.Equal(t, refreshInput.aid, claims.AID)
		assert.Equal(t, refreshInput.sid, claims.SID)
		assert.Equal(t, refreshInput.sid, claims.Subject)
		_, err = uuid.Parse(claims.ID)
		require.NoError(t, err)
	})

	t.Run("garbage input", func(t *testing.T) {
		t.Parallel()

		accessClaims, err := token.ExtractUnverifiedAccessTokenClaims("not-a-jwt")
		require.Error(t, err)
		assert.Nil(t, accessClaims)

		refreshClaims, err := token.ExtractUnverifiedRefreshTokenClaims("not-a-jwt")
		require.Error(t, err)
		assert.Nil(t, refreshClaims)
	})
}

func TestNewUserClaims(t *testing.T) {
	t.Parallel()

	const duration = time.Hour

	now := time.Now()

	claims, err := token.NewUserClaims(accessInput.uid, accessInput.aid, accessInput.sid, accessInput.email, accessInput.role, duration)
	require.NoError(t, err)
	require.NotNil(t, claims)

	assert.Equal(t, accessInput.uid, claims.UID)
	assert.Equal(t, accessInput.aid, claims.AID)
	assert.Equal(t, accessInput.role, claims.Role)
	assert.Equal(t, accessInput.sid, claims.SID)

	_, err = uuid.Parse(claims.ID)
	require.NoError(t, err)

	require.NotNil(t, claims.IssuedAt)
	require.NotNil(t, claims.ExpiresAt)
	assert.InDelta(t, float64(now.Unix()), float64(claims.IssuedAt.Unix()), 2)
	assert.Greater(t, claims.ExpiresAt.Unix(), claims.IssuedAt.Unix())
}

func TestNewRefreshTokenClaims(t *testing.T) {
	t.Parallel()

	const duration = 24 * time.Hour

	now := time.Now()

	claims, err := token.NewRefreshTokenClaims(refreshInput.uid, refreshInput.aid, refreshInput.sid, duration)
	require.NoError(t, err)
	require.NotNil(t, claims)

	assert.Equal(t, refreshInput.uid, claims.UID)
	assert.Equal(t, refreshInput.aid, claims.AID)
	assert.Equal(t, refreshInput.sid, claims.SID)
	assert.Equal(t, refreshInput.sid, claims.Subject)

	_, err = uuid.Parse(claims.ID)
	require.NoError(t, err)

	require.NotNil(t, claims.IssuedAt)
	require.NotNil(t, claims.ExpiresAt)
	assert.InDelta(t, float64(now.Unix()), float64(claims.IssuedAt.Unix()), 2)
	assert.Greater(t, claims.ExpiresAt.Unix(), claims.IssuedAt.Unix())
}

// A token signed with no key, or with anything but HMAC, is refused whatever its claims: the
// signing method is checked before the key is given.
func TestVerifyRefusesAnotherSigningMethod(t *testing.T) {
	t.Parallel()

	claims, err := token.NewUserClaims(1, 1, "s", "x@example.com", 1, time.Minute)
	require.NoError(t, err)

	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	_, err = token.VerifyAccessToken(unsigned, "secret")
	require.Error(t, err)
}
