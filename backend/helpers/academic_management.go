package helpers

import (
	"database/sql"
)

// EnsureAcademicManagementTables is a deprecated startup helper retained for API compatibility.
//
// ZERO RUNTIME DDL POLICY (Phase 31.16):
// Runtime schema creation is strictly removed. All academic management tables
// (class_teacher_assignments, student_attendance, notices) are declared and managed
// exclusively through versioned migration: backend/migrations/027_academic_management.sql.
func EnsureAcademicManagementTables(db *sql.DB) error {
	// Outside an explicitly local environment, schema changes come only from the
	// explicit migration step, never from a server starting up.
	if !RuntimeSchemaFallbackEnabled() {
		return nil
	}
	return nil
}
