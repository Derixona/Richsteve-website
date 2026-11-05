package helpers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// jwtTTL is how long an issued JWT (and its backing session row) stays valid.
const jwtTTL = 24 * time.Hour

// Claims is the JWT payload used across the app: the authenticated user's
// ID and role, plus the standard registered claims (expiry, issued-at, subject).
type Claims struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// jwtSecret reads the signing secret from the environment. Callers must
// ensure the environment has been loaded (main does this on startup), and must
// set a real secret in production -- there is no insecure fallback. Deployed
// environments require 32 characters; see ValidateDeploymentConfiguration.
func jwtSecret() ([]byte, error) {
	secret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if secret == "" {
		return nil, fmt.Errorf("JWT_SECRET is not configured")
	}
	if len(secret) < 16 {
		return nil, fmt.Errorf("JWT_SECRET is too short (need at least 16 characters)")
	}
	return []byte(secret), nil
}

// GenerateJWT creates and signs a JWT for the given user ID and role. It
// returns the signed token string and the expiry time that was embedded in
// its claims (also used by the caller to persist a matching session row for
// revocation support).
func GenerateJWT(userID, role string) (token string, expiresAt time.Time, err error) {
	userID = strings.TrimSpace(userID)
	role = strings.ToLower(strings.TrimSpace(role))
	if userID == "" {
		return "", time.Time{}, fmt.Errorf("user ID is required")
	}
	if role == "" {
		return "", time.Time{}, fmt.Errorf("role is required")
	}

	secret, err := jwtSecret()
	if err != nil {
		return "", time.Time{}, err
	}

	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", time.Time{}, fmt.Errorf("generate session ID: %w", err)
	}
	now := time.Now()
	expiresAt = now.Add(jwtTTL)
	claims := Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        hex.EncodeToString(nonce[:]),
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign jwt: %w", err)
	}
	return signed, expiresAt, nil
}

// ParseJWT validates a JWT's signature and expiry (and that it was signed
// with HMAC, rejecting any attempt to switch algorithms) and returns its
// claims on success.
func ParseJWT(tokenString string) (*Claims, error) {
	secret, err := jwtSecret()
	if err != nil {
		return nil, err
	}

	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("parse jwt: %w", err)
	}
	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}
	return claims, nil
}

// ValidateJWTConfiguration checks authentication configuration without issuing a session.
func ValidateJWTConfiguration() error {
	_, err := jwtSecret()
	return err
}
