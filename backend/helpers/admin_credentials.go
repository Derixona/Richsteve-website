package helpers

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
)

// EnsureAdminCredentialsTable creates the admin_credentials table if it
// doesn't already exist. It is applied defensively at startup (same pattern
// as EnsureSessionTable) so a fresh database works immediately even before
// migrations/011_admin_credential_overrides.sql has been run manually.
func EnsureAdminCredentialsTable(db *sql.DB) error {
	if db == nil {
		return fmt.Errorf("database is not configured")
	}

	// In production, database schema changes must be applied via explicit, controlled
	// migrations rather than silent runtime fallback DDL.
	if os.Getenv("DISABLE_RUNTIME_SCHEMA_FALLBACK") == "true" || os.Getenv("APP_ENV") == "production" {
		return nil
	}
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS admin_credentials (
			account_id      VARCHAR(100) PRIMARY KEY,
			password_hashed TEXT NOT NULL,
			updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		return fmt.Errorf("create admin_credentials table: %w", err)
	}
	return nil
}

// EffectiveAdminPasswordHash returns the password hash that should actually
// be checked for the given admin/admin-staff account ID: a runtime override
// stored in admin_credentials if one has been set via "change password",
// otherwise the baseline hash configured through the environment
// (ADMIN_PASSWORD_HASH / ADMIN_STAFF_PASSWORD_HASH).
func EffectiveAdminPasswordHash(db *sql.DB, accountID, envHash string) string {
	accountID = strings.TrimSpace(accountID)
	if db == nil || accountID == "" {
		return envHash
	}
	var override string
	if err := db.QueryRow("SELECT password_hashed FROM admin_credentials WHERE account_id = $1", accountID).Scan(&override); err == nil {
		if strings.TrimSpace(override) != "" {
			return override
		}
	}
	return envHash
}

// SetAdminPasswordOverride persists a new password hash for an admin/
// admin-staff account, so future logins and password-change verifications
// use it instead of the environment-configured baseline hash.
func SetAdminPasswordOverride(db *sql.DB, accountID, newHash string) error {
	accountID = strings.TrimSpace(accountID)
	if db == nil {
		return fmt.Errorf("database is not configured")
	}
	if accountID == "" {
		return fmt.Errorf("account ID is required")
	}
	if strings.TrimSpace(newHash) == "" {
		return fmt.Errorf("password hash is required")
	}
	_, err := db.Exec(
		"INSERT INTO admin_credentials (account_id, password_hashed, updated_at) VALUES ($1, $2, NOW()) ON CONFLICT (account_id) DO UPDATE SET password_hashed = EXCLUDED.password_hashed, updated_at = NOW()",
		accountID, newHash,
	)
	if err != nil {
		return fmt.Errorf("save admin password override: %w", err)
	}
	return nil
}
