package helpers

import (
	"database/sql"
	"fmt"
	"school-backend/email"
	"school-backend/models"
)

// NotifyStudentAndParent sends a notification to a student and their linked parent.
func NotifyStudentAndParent(db *sql.DB, student models.Student, subject, body string) error {
	studentErr := error(nil)
	if student.Email != "" {
		studentErr = email.SendEmail(student.Email, subject, body)
	}

	if db == nil {
		return studentErr
	}
	var parent models.Parent
	err := db.QueryRow(`SELECT id, full_name, email FROM parents WHERE child_reg_number = $1 LIMIT 1`, student.RegNumber).Scan(&parent.ID, &parent.FullName, &parent.Email)
	if err == nil && parent.Email != "" {
		parentBody := fmt.Sprintf("Dear %s (Parent/Guardian of %s),\n\n%s", parent.FullName, student.FullName, body)
		if err := email.SendEmail(parent.Email, subject, parentBody); studentErr == nil && err != nil {
			studentErr = err
		}
	}
	return studentErr
}
