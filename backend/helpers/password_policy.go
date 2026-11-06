package helpers

import "database/sql"

// MinPasswordLength is the shortest password anyone may choose (audit RSA-009).
const MinPasswordLength = 8

// RevokeOtherSessions ends every session of an account except the one making the
// request, so that changing a password actually locks out whoever had the old one.
func RevokeOtherSessions(db *sql.DB, userID, role, keepToken string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE user_id = $1 AND role = $2 AND token <> $3`, userID, role, keepToken)
	return err
}
