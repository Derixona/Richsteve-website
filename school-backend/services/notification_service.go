package services

import (
	"database/sql"
	"fmt"
	"log"
	"school-backend/email"
	"strings"
)

// NotificationService handles sending notifications to students and parents
type NotificationService struct {
	DB *sql.DB
}

// NewNotificationService creates a new notification service instance
func NewNotificationService(db *sql.DB) *NotificationService {
	return &NotificationService{DB: db}
}

// SendStudentNotification sends an email to a student
func (ns *NotificationService) SendStudentNotification(studentID int, subject, message string) error {
	var studentEmail string
	if err := ns.DB.QueryRow("SELECT email FROM students WHERE id = $1", studentID).Scan(&studentEmail); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("student not found")
		}
		return fmt.Errorf("query student: %w", err)
	}

	if strings.TrimSpace(studentEmail) == "" {
		return fmt.Errorf("student has no email address")
	}

	if err := email.SendEmail(studentEmail, subject, message); err != nil {
		log.Printf("Failed to send email to student %d: %v", studentID, err)
		return fmt.Errorf("send email: %w", err)
	}

	return nil
}

// SendParentNotification sends an email to a parent
func (ns *NotificationService) SendParentNotification(parentID int, subject, message string) error {
	var parentEmail string
	if err := ns.DB.QueryRow("SELECT email FROM parents WHERE id = $1", parentID).Scan(&parentEmail); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("parent not found")
		}
		return fmt.Errorf("query parent: %w", err)
	}

	if strings.TrimSpace(parentEmail) == "" {
		return fmt.Errorf("parent has no email address")
	}

	if err := email.SendEmail(parentEmail, subject, message); err != nil {
		log.Printf("Failed to send email to parent %d: %v", parentID, err)
		return fmt.Errorf("send email: %w", err)
	}

	return nil
}

// SendStudentAndParentNotification sends the same notification to a student and their linked parents
// Returns error only if student notification fails; parent notification failures are logged but don't fail the entire operation
func (ns *NotificationService) SendStudentAndParentNotification(studentID int, subject, message string) error {
	// Send to student
	if err := ns.SendStudentNotification(studentID, subject, message); err != nil {
		return fmt.Errorf("send student notification: %w", err)
	}

	// Send to all linked parents
	parents, err := ns.GetStudentParents(studentID)
	if err != nil {
		log.Printf("Warning: Could not retrieve parents for student %d: %v", studentID, err)
		return nil // Don't fail if we can't get parents
	}

	for _, parentID := range parents {
		if err := ns.SendParentNotification(parentID, subject, message); err != nil {
			log.Printf("Warning: Failed to send notification to parent %d: %v", parentID, err)
			// Continue with other parents even if one fails
		}
	}

	return nil
}

// GetStudentParents retrieves all parent IDs linked to a student
func (ns *NotificationService) GetStudentParents(studentID int) ([]int, error) {
	query := "SELECT parent_id FROM parent_children WHERE student_id = $1"
	rows, err := ns.DB.Query(query, studentID)
	if err != nil {
		return nil, fmt.Errorf("query parents: %w", err)
	}
	defer rows.Close()

	var parentIDs []int
	for rows.Next() {
		var parentID int
		if err := rows.Scan(&parentID); err != nil {
			return nil, fmt.Errorf("scan parent: %w", err)
		}
		parentIDs = append(parentIDs, parentID)
	}

	return parentIDs, rows.Err()
}

// NotifyResultPublication sends notifications when results are published
func (ns *NotificationService) NotifyResultPublication(classID int, sessionID int, termID int) error {
	// Get class name, session name, term name
	var className, sessionName, termName string
	if err := ns.DB.QueryRow("SELECT name FROM classes WHERE id = $1", classID).Scan(&className); err != nil {
		return fmt.Errorf("get class: %w", err)
	}
	if err := ns.DB.QueryRow("SELECT name FROM academic_sessions WHERE id = $1", sessionID).Scan(&sessionName); err != nil {
		return fmt.Errorf("get session: %w", err)
	}
	if err := ns.DB.QueryRow("SELECT name FROM terms WHERE id = $1", termID).Scan(&termName); err != nil {
		return fmt.Errorf("get term: %w", err)
	}

	// Get all students in the class. Filtered by status like every other
	// class roster, so a graduated or departed student is never notified
	// about a result published for their old class.
	query := "SELECT id FROM students WHERE class = $1 AND status = 'active'"
	rows, err := ns.DB.Query(query, className)
	if err != nil {
		return fmt.Errorf("query students: %w", err)
	}
	defer rows.Close()

	subject := fmt.Sprintf("Academic Result Publication - %s %s", termName, sessionName)
	message := fmt.Sprintf(
		"Dear Student,\n\n"+
			"Your academic results for %s %s have been published.\n\n"+
			"Please log in to your dashboard to view your results.\n\n"+
			"Best regards,\n"+
			"Richsteve Academy",
		termName, className)

	failedCount := 0
	successCount := 0

	for rows.Next() {
		var studentID int
		if err := rows.Scan(&studentID); err != nil {
			log.Printf("Error scanning student: %v", err)
			failedCount++
			continue
		}

		if err := ns.SendStudentAndParentNotification(studentID, subject, message); err != nil {
			log.Printf("Failed to notify student %d: %v", studentID, err)
			failedCount++
		} else {
			successCount++
		}
	}

	if failedCount > 0 {
		log.Printf("Result publication notifications: %d succeeded, %d failed", successCount, failedCount)
	}

	return rows.Err()
}

// NotifyPayment sends payment notifications to student and parent
func (ns *NotificationService) NotifyPayment(studentID int, paymentAmount float64, paymentStatus string) error {
	var studentName string
	if err := ns.DB.QueryRow("SELECT full_name FROM students WHERE id = $1", studentID).Scan(&studentName); err != nil {
		return fmt.Errorf("get student: %w", err)
	}

	subject := fmt.Sprintf("Payment Notification - %s", paymentStatus)
	message := fmt.Sprintf(
		"Dear Parent,\n\n"+
			"A payment of ₦%.2f has been recorded for %s.\n"+
			"Payment Status: %s\n\n"+
			"Please log in to your dashboard for more details.\n\n"+
			"Best regards,\n"+
			"Richsteve Academy",
		paymentAmount, studentName, paymentStatus)

	return ns.SendStudentAndParentNotification(studentID, subject, message)
}
