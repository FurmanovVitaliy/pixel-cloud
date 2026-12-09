package token

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// CreateAccessToken creates the access token.
func CreateAccessToken(uid int64, aid int32, sid, email string, role int32, duration time.Duration, secretKey string) (string, *UserClaims, error) {
	claims, err := NewUserClaims(uid, aid, sid, email, role, duration)
	if err != nil { //coverage:ignore crypto/rand does not fail
		return "", nil, err
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	tokenStr, err := token.SignedString([]byte(secretKey))
	if err != nil { //coverage:ignore signing with an HMAC key does not fail
		return "", nil, fmt.Errorf("error signing token: %w", err)
	}

	return tokenStr, claims, nil
}

// VerifyAccessToken returns the claims of the access token after checking its HMAC signature.
func VerifyAccessToken(tokenStr, secretKey string) (*UserClaims, error) {
	return verify(tokenStr, secretKey, &UserClaims{})
}

// CreateRefreshToken creates the refresh token.
func CreateRefreshToken(uid int64, aid int32, sid string, duration time.Duration, secretKey string) (string, *RefreshTokenClaims, error) {
	claims, err := NewRefreshTokenClaims(uid, aid, sid, duration)
	if err != nil { //coverage:ignore crypto/rand does not fail
		return "", nil, err
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	tokenStr, err := token.SignedString([]byte(secretKey))
	if err != nil { //coverage:ignore signing with an HMAC key does not fail
		return "", nil, fmt.Errorf("error signing token: %w", err)
	}

	return tokenStr, claims, nil
}

// VerifyRefreshToken returns the claims of the refresh token after checking its HMAC signature.
func VerifyRefreshToken(tokenStr, secretKey string) (*RefreshTokenClaims, error) {
	return verify(tokenStr, secretKey, &RefreshTokenClaims{})
}

// ExtractUnverifiedRefreshTokenClaims parses the refresh token's claims without verifying its signature.
func ExtractUnverifiedRefreshTokenClaims(tokenString string) (*RefreshTokenClaims, error) {
	token, _, err := new(jwt.Parser).ParseUnverified(tokenString, &RefreshTokenClaims{})
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	claims, ok := token.Claims.(*RefreshTokenClaims)
	if !ok { //coverage:ignore the parser fills the claims it is given
		return nil, errors.New("invalid token claims")
	}

	return claims, nil
}

// ExtractUnverifiedAccessTokenClaims reads the claims without checking the signature. Use it
// only to find the app whose secret then verifies the token.
func ExtractUnverifiedAccessTokenClaims(tokenString string) (*UserClaims, error) {
	token, _, err := new(jwt.Parser).ParseUnverified(tokenString, &UserClaims{})
	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	claims, ok := token.Claims.(*UserClaims)
	if !ok { //coverage:ignore the parser fills the claims it is given
		return nil, errors.New("invalid token claims")
	}

	return claims, nil
}

// verify parses the token into claims and checks its HMAC signature with secretKey.
func verify[C jwt.Claims](tokenStr, secretKey string, claims C) (C, error) {
	var none C

	token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (any, error) {
		// verify the signing method
		_, ok := token.Method.(*jwt.SigningMethodHMAC)
		if !ok {
			return nil, errors.New("invalid token signing method")
		}

		return []byte(secretKey), nil
	})
	if err != nil {
		return none, fmt.Errorf("error parsing token: %w", err)
	}

	parsed, ok := token.Claims.(C)
	if !ok { //coverage:ignore the parser fills the claims it is given
		return none, errors.New("invalid token claims")
	}

	return parsed, nil
}
