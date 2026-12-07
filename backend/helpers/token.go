package helpers

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

var sessionDB *sql.DB

// SetSessionDB stores the active database handle used for session persistence.
// It receives the project database connection and allows token storage to survive app restarts.
func SetSessionDB(db *sql.DB) {
	sessionDB = db
}

// Runtime schema creation was removed in Checkpoint 4 C1. The sessions table is
// declared by migration 007_jwt_sessions.sql and changed only by the separately
// authorized -migrate command; normal server startup performs no DDL here.

// GenerateToken issues a signed JWT (see GenerateJWT) for the given user ID
// and role, and records it in the sessions table so that logout can revoke
// it before its natural expiry.
func GenerateToken(userID, role string) (string, error) {
	token, expiresAt, err := GenerateJWT(userID, role)
	if err != nil {
		return "", err
	}
	if sessionDB == nil {
		return "", fmt.Errorf("session database is not configured")
	}

	if _, err := sessionDB.Exec(
		"INSERT INTO sessions (token, user_id, role, expires_at, created_at) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (token) DO UPDATE SET user_id = EXCLUDED.user_id, role = EXCLUDED.role, expires_at = EXCLUDED.expires_at, created_at = EXCLUDED.created_at",
		token,
		userID,
		strings.ToLower(strings.TrimSpace(role)),
		expiresAt,
		time.Now(),
	); err != nil {
		return "", fmt.Errorf("save token to database: %w", err)
	}
	return token, nil
}

// ValidateToken verifies the JWT's signature and expiry locally, then
// confirms it hasn't been revoked (e.g. via logout) by checking that a
// matching, unexpired row still exists in the sessions table. Both checks
// must pass: a validly-signed-but-logged-out token, and an unexpired
// session row for a token with a bad/expired signature, are both rejected.
func ValidateToken(token string) (userID string, role string, ok bool) {
	if strings.TrimSpace(token) == "" {
		return "", "", false
	}

	claims, err := ParseJWT(token)
	if err != nil {
		return "", "", false
	}

	if sessionDB == nil {
		return "", "", false
	}

	var expiresAt time.Time
	if err := sessionDB.QueryRow(`SELECT expires_at FROM sessions WHERE token = $1
        AND (role <> 'student' OR EXISTS (
            SELECT 1 FROM students s WHERE s.id::text = sessions.user_id
            AND s.status NOT IN ('inactive', 'pending')
        ))`, token).Scan(&expiresAt); err != nil {
		// No matching session row means the token was revoked (logout) or
		// never issued by this server.
		return "", "", false
	}

	if time.Now().After(expiresAt) {
		DeleteToken(token)
		return "", "", false
	}

	return claims.UserID, claims.Role, true
}

// DeleteToken removes a token from the session table when a user logs out or a token expires.
// It receives the token string and deletes the matching database record.
func DeleteToken(token string) error {
	if sessionDB == nil {
		return fmt.Errorf("session database is not configured")
	}
	if strings.TrimSpace(token) == "" {
		return nil
	}
	_, err := sessionDB.Exec("DELETE FROM sessions WHERE token = $1", token)
	return err
}

// GenerateTempPassword creates a short random password to send to a new teacher or parent.
// It receives no arguments and returns a temporary password string.
func GenerateTempPassword() (string, error) {
	rawBytes := make([]byte, 8)
	_, err := rand.Read(rawBytes)
	if err != nil {
		return "", fmt.Errorf("error generating temporary password")
	}
	convertBytes := hex.EncodeToString(rawBytes)
	return convertBytes, nil
}
