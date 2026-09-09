package helpers

import (
	"database/sql"
	"fmt"
	"time"
)

// GenerateRegNumber returns the next unique student registration number,
// backed by the durable Postgres sequence `student_reg_number_seq` (see
// migrations/009_student_lifecycle_and_promotion.sql). Unlike an in-memory
// counter, this survives server restarts and is safe across multiple
// server instances -- Postgres guarantees nextval() is atomic and never
// returns the same value twice.
func GenerateRegNumber(db *sql.DB) (string, error) {
	var next int64
	if err := db.QueryRow("SELECT nextval('student_reg_number_seq')").Scan(&next); err != nil {
		return "", fmt.Errorf("generate registration number: %w", err)
	}
	return fmt.Sprintf("RCCU/%d/%05d", time.Now().Year(), next), nil
}

// GenerateEmployeeNumber returns the next unique teacher employee number,
// backed by the durable Postgres sequence `teacher_employee_number_seq`.
func GenerateEmployeeNumber(db *sql.DB) (string, error) {
	var next int64
	if err := db.QueryRow("SELECT nextval('teacher_employee_number_seq')").Scan(&next); err != nil {
		return "", fmt.Errorf("generate employee number: %w", err)
	}
	return fmt.Sprintf("EMP-%d-%05d", time.Now().Year(), next), nil
}
