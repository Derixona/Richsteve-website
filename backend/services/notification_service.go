package services

import (
	"database/sql"
	"fmt"
	"log"
	"school-backend/email"
	"school-backend/models"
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

// The two mailers NotifyPayment routes to.
//
// They are variables rather than direct calls so the ROUTING can be exercised
// without a mail server. What the tests around this are about is which
// recipient receives which message, and that is not observable at all if the
// mailer underneath is dialling SMTP. Production never assigns them; see
// notification_service_test.go.
var (
	sendStudentPaymentReceipt = email.SendPaymentReceipt
	sendParentPaymentReceipt  = email.SendPaymentReceiptToParent
)

// NotifyPayment tells a student and their linked parents that a payment has
// been approved by the school.
//
// IT DECIDES WHO IS TOLD, NOT WHAT THEY ARE TOLD. Every word of both messages
// lives in the email package -- email.SendPaymentReceipt for the student,
// email.SendPaymentReceiptToParent for each guardian -- and this method
// composes none of it. That split is the whole point of the method: it is the
// event half of the notification, and the mailer is the single place message
// content is written, so changing a receipt's wording is an edit in one file
// and cannot leave a second, stale copy of that receipt in the codebase.
//
// THE TWO MESSAGES ARE DIFFERENT ON PURPOSE. A student's receipt addresses them
// about their own payment; a parent's receipt names the child the payment was
// made for. This replaced a version that built one generic body and handed it
// to SendStudentAndParentNotification, which is the right tool for an
// announcement that is deliberately identical for everybody and the wrong one
// for a receipt that is not. Both messages are receipts the email package
// already defined; nothing here restates them.
//
// WHICH EVENT THIS IS. The school approving a payment -- not Paystack
// confirming that a card was charged. The only caller reaches this from the
// transition INTO 'approved', so a payment the gateway verified but the office
// has not reviewed notifies nobody; see PaymentHandler.notifyPaymentApproved.
//
// A student is expected to have more than one guardian on their account and
// every linked parent is sent the receipt. One parent's delivery failing does
// not stop the others: the loop below logs and continues. It does not undo
// anything either -- the approval is already recorded in PostgreSQL before this
// runs, and a mail outage must never be reported to the office as an approval
// that did not happen. Only the student's own failure is returned, matching
// SendStudentAndParentNotification, and the caller logs it.
func (ns *NotificationService) NotifyPayment(student models.Student, payment models.Payment) error {
	var studentErr error

	if err := sendStudentPaymentReceipt(student, payment); err != nil {
		log.Printf("Failed to send the payment receipt to student %d: %v", student.ID, err)
		studentErr = fmt.Errorf("send student payment receipt: %w", err)
	}

	// The linked parents, read from parent_children -- the relationship the
	// rest of this application authorises against, rather than the legacy
	// child_reg_number column. Reusing ParentService's own lookup keeps "who are
	// this student's guardians?" answered in one place, and it leaves a
	// deactivated parent account out, which is what the is_active filter there
	// is for.
	parents, err := NewParentService(ns.DB).GetAllStudentParents(student.ID)
	if err != nil {
		log.Printf("Warning: could not retrieve parents for student %d: %v", student.ID, err)
		return studentErr
	}

	for _, parent := range parents {
		if err := sendParentPaymentReceipt(parent, student, payment); err != nil {
			// Logged and skipped rather than returned early: every remaining
			// parent is as entitled to this receipt as the one that failed.
			log.Printf("Warning: failed to send the payment receipt for student %d to parent %d: %v",
				student.ID, parent.ID, err)
		}
	}

	return studentErr
}
