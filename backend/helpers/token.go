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

// EnsureSessionTable creates the sessions table if it does not already
// exist, and upgrades it in place if it was created by an older version of
// this app. Sessions now store a signed JWT (see helpers/jwt.go) rather than
// a bare random string, purely so that a logged-out/expired token can be
// revoked server-side -- the JWT's signature and expiry are still verified
// independently on every request in ValidateToken.
func EnsureSessionTable() error {
	if sessionDB == nil {
		return fmt.Errorf("session database is not configured")
	}

	// Outside an explicitly local environment, schema changes come only from the
	// explicit migration step, never from a server starting up.
	if !RuntimeSchemaFallbackEnabled() {
		return nil
	}

	_, err := sessionDB.Exec(`
		CREATE TABLE IF NOT EXISTS sessions (
			token TEXT PRIMARY KEY,
			user_id VARCHAR(128) NOT NULL,
			role VARCHAR(30) NOT NULL DEFAULT '',
			expires_at TIMESTAMPTZ NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		return fmt.Errorf("create sessions table: %w", err)
	}
	// Defensive upgrades for databases created by earlier versions of this
	// app, where "role" didn't exist yet and "token" was a short VARCHAR
	// (too small to hold a JWT).
	if _, err := sessionDB.Exec(`ALTER TABLE sessions ADD COLUMN IF NOT EXISTS role VARCHAR(30) NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("add role column to sessions table: %w", err)
	}
	if _, err := sessionDB.Exec(`ALTER TABLE sessions ALTER COLUMN token TYPE TEXT`); err != nil {
		return fmt.Errorf("widen sessions token column: %w", err)
	}
	if _, err := sessionDB.Exec(`CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions (user_id)`); err != nil {
		return fmt.Errorf("create sessions index: %w", err)
	}
	if _, err := sessionDB.Exec(`CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions (expires_at)`); err != nil {
		return fmt.Errorf("create sessions expiry index: %w", err)
	}
	return nil
}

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
// Employee sessions must still match the current employee role. This closes a
// concurrent-login race where an old role was read before a demotion but its
// session row was inserted after the role-change transaction revoked sessions.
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
        ))
        AND (
            sessions.role NOT IN ('teacher', 'staff')
            OR (sessions.role = 'staff' AND sessions.user_id = 'admin_staff')
            OR EXISTS (
                SELECT 1 FROM teachers t
                WHERE t.id::text = sessions.user_id
                  AND LOWER(BTRIM(t.role)) = 'teacher'
                  AND (CASE WHEN LOWER(BTRIM(COALESCE(t.employee_role, ''))) = 'admin staff'
                       THEN 'staff' ELSE 'teacher' END) = sessions.role
            )
        )`, token).Scan(&expiresAt); err != nil {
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
