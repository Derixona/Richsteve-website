package helpers

import (
	"database/sql"
	"fmt"
)

// ActiveAcademicSession returns the ID and name of the school's current
// active academic session. Registration and result entry should always
// use this instead of asking a human to type the session in by hand.
func ActiveAcademicSession(db *sql.DB) (id int, name string, err error) {
	err = db.QueryRow("SELECT id, name FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1").Scan(&id, &name)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, "", fmt.Errorf("no active academic session has been configured; ask an administrator to create and activate one")
		}
		return 0, "", fmt.Errorf("load active academic session: %w", err)
	}
	return id, name, nil
}

// ActiveTerm returns the ID and name of the current active term for the
// given academic session.
func ActiveTerm(db *sql.DB, sessionID int) (id int, name string, err error) {
	err = db.QueryRow("SELECT id, name FROM terms WHERE session_id = $1 AND status = 'active' ORDER BY id DESC LIMIT 1", sessionID).Scan(&id, &name)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, "", fmt.Errorf("no active term has been configured for this session; ask an administrator to activate one")
		}
		return 0, "", fmt.Errorf("load active term: %w", err)
	}
	return id, name, nil
}

// IsOfficialClass reports whether the given class name exists in the
// school-controlled classes table. Registration and promotion must never
// accept an arbitrary, freely-typed class name.
func IsOfficialClass(db *sql.DB, className string) (bool, error) {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM classes WHERE name = $1", className).Scan(&count); err != nil {
		return false, fmt.Errorf("validate class: %w", err)
	}
	return count > 0, nil
}
