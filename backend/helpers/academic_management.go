package helpers

import (
	"database/sql"
	"os"
)

// EnsureAcademicManagementTables is a deprecated startup helper retained for API compatibility.
//
// ZERO RUNTIME DDL POLICY (Phase 31.16):
// Runtime schema creation is strictly removed. All academic management tables
// (class_teacher_assignments, student_attendance, notices) are declared and managed
// exclusively through versioned migration: backend/migrations/027_academic_management.sql.
func EnsureAcademicManagementTables(db *sql.DB) error {
	// In production, database schema changes must be applied via explicit, controlled
	// migrations rather than silent runtime fallback DDL.
	if os.Getenv("DISABLE_RUNTIME_SCHEMA_FALLBACK") == "true" || os.Getenv("APP_ENV") == "production" {
		return nil
	}
	return nil
}
