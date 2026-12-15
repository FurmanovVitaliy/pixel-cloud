package token

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// UserClaims is the user claims.
type UserClaims struct {
	UID  int64 `json:"uid"`
	AID  int32 `json:"aid"`
	Role int32 `json:"role"`
	// SID is the server session the token was issued for; revoking that session revokes
	// the token for other services too.
	SID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// RefreshTokenClaims is the refresh token claims.
type RefreshTokenClaims struct {
	UID int64  `json:"uid"`
	AID int32  `json:"aid"`
	SID string `json:"sid"`
	jwt.RegisteredClaims
}

// NewUserClaims creates the user claims.
func NewUserClaims(uid int64, aid int32, sid, email string, role int32, duration time.Duration) (*UserClaims, error) {
	tokenID, err := uuid.NewRandom()
	if err != nil { //coverage:ignore crypto/rand does not fail
		return nil, fmt.Errorf("error generating token ID: %w", err)
	}

	return &UserClaims{
		UID:  uid,
		AID:  aid,
		Role: role,
		SID:  sid,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        tokenID.String(),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(duration)),
		},
	}, nil
}

// NewRefreshTokenClaims creates a refresh token claims.
func NewRefreshTokenClaims(uid int64, aid int32, sid string, duration time.Duration) (*RefreshTokenClaims, error) {
	tokenID, err := uuid.NewRandom()
	if err != nil { //coverage:ignore crypto/rand does not fail
		return nil, fmt.Errorf("error generating token ID: %w", err)
	}

	return &RefreshTokenClaims{
		UID: uid,
		AID: aid,
		SID: sid,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        tokenID.String(),
			Subject:   sid,
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(duration)),
		},
	}, nil
}
