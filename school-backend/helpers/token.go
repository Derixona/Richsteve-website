package helpers

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

type Token struct {
	Token    string
	UserId   string
	ExpireAt time.Time
}

var sessionDB *sql.DB

// SetSessionDB stores the active database handle used for session persistence.
// It receives the project database connection and allows token storage to survive app restarts.
func SetSessionDB(db *sql.DB) {
	sessionDB = db
}

// EnsureSessionTable creates the sessions table if it does not already exist.
// It receives no arguments and makes the database-backed session model available to the app.
func EnsureSessionTable() error {
	if sessionDB == nil {
		return fmt.Errorf("session database is not configured")
	}

	_, err := sessionDB.Exec(`
		CREATE TABLE IF NOT EXISTS sessions (
			token VARCHAR(128) NOT NULL,
			user_id VARCHAR(128) NOT NULL,
			expires_at DATETIME NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (token)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
	`)
	if err != nil {
		return fmt.Errorf("create sessions table: %w", err)
	}
	return nil
}

// GenerateToken creates a random token, saves it in the database, and returns it to the caller.
// It receives the authenticated user ID, stores the token with an expiry date, and returns the token string.
func GenerateToken(userID string) (string, error) {
	if strings.TrimSpace(userID) == "" {
		return "", fmt.Errorf("user ID is required")
	}
	if sessionDB == nil {
		return "", fmt.Errorf("session database is not configured")
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return "", fmt.Errorf("error generating token: %w", err)
	}

	token := hex.EncodeToString(rawBytes)
	expiryTime := time.Now().Add(24 * time.Hour)
	if _, err := sessionDB.Exec(
		"INSERT INTO sessions (token, user_id, expires_at, created_at) VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE user_id = VALUES(user_id), expires_at = VALUES(expires_at), created_at = VALUES(created_at)",
		token,
		userID,
		expiryTime,
		time.Now(),
	); err != nil {
		return "", fmt.Errorf("save token to database: %w", err)
	}
	return token, nil
}

// ValidateToken checks whether a token exists, is still valid, and belongs to a logged-in user.
// It receives the token string and returns the user ID plus whether it is valid.
func ValidateToken(token string) (string, bool) {
	if sessionDB == nil || strings.TrimSpace(token) == "" {
		return "", false
	}

	var userID string
	var expiresAt time.Time
	if err := sessionDB.QueryRow("SELECT user_id, expires_at FROM sessions WHERE token = ?", token).Scan(&userID, &expiresAt); err != nil {
		return "", false
	}

	if time.Now().After(expiresAt) {
		DeleteToken(token)
		return "", false
	}
	return userID, true
}

// DeleteToken removes a token from the session table when a user logs out or a token expires.
// It receives the token string and deletes the matching database record.
func DeleteToken(token string) {
	if sessionDB == nil || strings.TrimSpace(token) == "" {
		return
	}
	_, _ = sessionDB.Exec("DELETE FROM sessions WHERE token = ?", token)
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
