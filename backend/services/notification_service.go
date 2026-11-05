package services

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"school-backend/email"
	"school-backend/models"
	"school-backend/sms"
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
	query := "SELECT parent_id FROM parent_children WHERE student_id = $1 AND verification_status = 'verified'"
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

// maxResultPublicationSMSRecipients bounds how many texts ONE result
// publication may queue, however many students the class holds and however many
// guardians each of them has.
//
// It exists because this is the only event in the application that fans out to
// a whole class, and therefore the only one where a single click can turn into
// an unbounded bill. A ceiling makes the worst case of a mistake -- a
// mis-clicked checkbox, a class rostered wrong -- a known, small amount of money
// rather than "every family on the roll". When the limit is reached the rest are
// skipped LOUDLY: the log line names the class and how many were left out, so
// the office can run the publication again for the remainder deliberately
// instead of the application quietly spending on its behalf.
//
// It is deliberately not an environment variable. A recipient ceiling that
// operations can raise without a code review is not a ceiling.
const maxResultPublicationSMSRecipients = 25

// NotifyResultPublication sends notifications when results are published.
//
// notifyBySMS is the explicit, per-publication decision to ALSO text the
// families, and it must be requested deliberately by whoever publishes. It
// defaults to false at every caller, so a result publication -- the single
// highest-fan-out event in this application -- costs nothing unless somebody
// asks for it. Even when requested, each recipient must still have consented
// and hold a usable number, and the batch is capped; see
// maxResultPublicationSMSRecipients.
//
// Email behaviour is unchanged and unconditional. The SMS decision never
// suppresses an email, and a failure to queue a text never fails a publication
// that has already been recorded.
func (ns *NotificationService) NotifyResultPublication(classID int, sessionID int, termID int, notifyBySMS bool) error {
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

	// The SMS half, if the publisher asked for it. A counter rather than a
	// per-student check so the ceiling applies to the publication as a whole:
	// a class of thirty with two guardians each is ninety families, and the
	// limit has to be about the total spend, not about any one student.
	smsQueued := 0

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

		if notifyBySMS {
			smsQueued += ns.queueResultPublicationSMS(studentID, className, termName, sessionName,
				maxResultPublicationSMSRecipients-smsQueued)
		}
	}

	if notifyBySMS && smsQueued > 0 {
		log.Printf("Result publication for class %q: queued %d SMS notification(s)", className, smsQueued)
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

	// The SMS half. It runs last, after every email, so that nothing about the
	// text channel -- its own configuration, the outbox table, the extra
	// queries -- can change the order or the outcome of the email work above.
	//
	// Its return value is deliberately discarded. An approval is recorded in
	// PostgreSQL before this method is entered; a text message is a courtesy
	// that must not be able to report a committed approval as failed.
	queuePaymentApprovedSMS(ns.DB, student, payment, parents)

	return studentErr
}

// queuePaymentApprovedSMS records the "your payment was approved" texts.
//
// IT IS CALLED ONLY ON THE APPROVAL TRANSITION, by NotifyPayment, which only the
// office's approval reaches. It is not called when Paystack verifies a
// transaction -- see PaymentHandler.notifyPaymentApproved -- so a payment the
// gateway confirmed but nobody has reviewed texts no one, and a payment the
// office REJECTED sends no approval text at all, because a rejection never
// reaches this function.
//
// The dedupe key carries the payment id and the recipient, so the application
// cannot ask Brevo to send the same receipt twice even if this is somehow
// reached again: a repeated approval, a retried request or two workers sweeping
// concurrently all collide on the outbox's UNIQUE constraint and produce one
// row, one message. That matters more here than anywhere else in the
// application, because Brevo's SMS endpoint documents no idempotency key, so
// without this key "send it again" and "send a second copy" are the same
// request.
func queuePaymentApprovedSMS(db *sql.DB, student models.Student, payment models.Payment, parents []models.Parent) {
	if !sms.Enabled() {
		// Checked before any query rather than left to Enqueue. When SMS is off
		// the approval path should do no SMS work at all, not three queries
		// whose results are then thrown away.
		return
	}

	// NGN rather than helpers.FormatNaira's "₦". The naira sign is not in the
	// GSM-7 alphabet, so one of them forces the whole message into UCS-2 and
	// cuts the characters a single segment holds from 160 to 70 -- the family
	// gets a longer, joined message and the school pays for the extra segment.
	amount := fmt.Sprintf("NGN %.2f", payment.AmountPaid)
	reg := student.RegNumber
	if reg == "" {
		reg = payment.StudentRegNumber
	}

	studentBody := fmt.Sprintf(
		"Richsteve Academy: Your payment of %s (Reg: %s) has been approved. Thank you.",
		amount, reg)

	subject := smsSubjectOf(student.ID, student.FullName, student.PhoneNumber, student.SMSConsent, parents)

	// No ceiling: this is one family, not a class. The outbox worker's own
	// bounded batch is what limits spend per sweep.
	subject.queue(db, "payment_approved",
		fmt.Sprintf("payment_approved:%d", payment.ID),
		0, studentBody,
		func(childName string) string {
			return fmt.Sprintf(
				"Richsteve Academy: Your payment of %s for %s (Reg: %s) has been approved. Thank you.",
				amount, childName, reg)
		})
}

// queueResultPublicationSMS is the per-student half of a result publication that
// the publisher explicitly asked to announce by text.
//
// remaining is how much of the publication's recipient ceiling is left, and it
// is passed in rather than read from a package variable so the ceiling belongs
// to one publication rather than to the process. Returns how many texts were
// queued.
func (ns *NotificationService) queueResultPublicationSMS(studentID int, className, termName, sessionName string, remaining int) int {
	if remaining <= 0 {
		log.Printf("Result publication for class %q: the SMS recipient limit (%d) is reached; student %d and any further families were not texted",
			className, maxResultPublicationSMSRecipients, studentID)
		return 0
	}

	// The guardians are read here rather than passed in because this loop is
	// per-student and no earlier step has needed them.
	parents, err := NewParentService(ns.DB).GetAllStudentParents(studentID)
	if err != nil {
		log.Printf("Warning: could not retrieve the guardians of student %d for the result SMS: %v", studentID, err)
		return 0
	}

	var name, phone string
	var consent bool
	if err := ns.DB.QueryRow(
		"SELECT full_name, COALESCE(phone_number, ''), sms_consent FROM students WHERE id = $1",
		studentID).Scan(&name, &phone, &consent); err != nil {
		log.Printf("Warning: could not read the SMS details for student %d: %v", studentID, err)
		return 0
	}

	studentBody := fmt.Sprintf(
		"Richsteve Academy: Results for %s %s (%s) have been published. Please log in to view them.",
		termName, sessionName, className)

	subject := smsSubjectOf(studentID, name, phone, consent, parents)

	// The ceiling is applied across the student and their guardians together,
	// since a class of thirty with two guardians each is ninety families and the
	// limit has to bound the total spend rather than any one student.
	return subject.queue(ns.DB, "result_published",
		fmt.Sprintf("result_published:%s:%s:%s", className, sessionName, termName),
		remaining, studentBody,
		func(childName string) string {
			return fmt.Sprintf(
				"Richsteve Academy: Results for %s (%s) have been published. Please log in to view them.",
				childName, className)
		})
}

// smsSubject is one student resolved into exactly the facts an SMS decision
// needs, together with the guardians linked to them.
//
// It exists so that the two events that can text a family -- an approved
// payment and a published result -- make the SAME decision by running the same
// code. Consent, number normalisation and duplicate suppression are properties
// of messaging a family, not of an event, and a second copy of that decision is
// a second place for it to drift.
type smsSubject struct {
	id      int
	name    string
	phone   string
	consent bool
	parents []models.Parent
}

// smsSubjectOf assembles the subject from already-read values. Passing the
// student's facts in rather than looking them up again keeps the caller, which
// holds them, as the single place they are read.
func smsSubjectOf(id int, name, phone string, consent bool, parents []models.Parent) smsSubject {
	return smsSubject{id: id, name: name, phone: phone, consent: consent, parents: parents}
}

// queue records at most maxRecipients notifications for this subject and their
// guardians, and returns how many rows it added.
//
// EVERY RECIPIENT IS DECIDED SEPARATELY. The student is texted only if the
// student consented; each guardian is texted only if that guardian consented.
// Consent is never inherited -- one family member agreeing is not another
// agreeing, and a phone number on file is not agreement by itself. A guardian
// who has not consented is skipped in silence, because it is the ordinary case
// and not a problem to be reported.
//
// maxRecipients <= 0 means no ceiling, which is the right answer for an event
// about one family. Bulk events pass a positive number; see
// maxResultPublicationSMSRecipients.
//
// keyPrefix identifies the EVENT INSTANCE -- a payment, a publication -- and is
// combined with the recipient to form the dedupe key, so the same event can
// reach several people while never reaching one of them twice.
//
// Nothing here sends. Enqueue records a row; the outbox worker delivers it. A
// failure of any kind is logged and swallowed: the event this reports has
// already been committed, and a text message must not be able to un-commit it.
func (s smsSubject) queue(db *sql.DB, event, keyPrefix string, maxRecipients int, studentBody string, parentBody func(childName string) string) int {
	queued := 0

	recordFailure := func(recipientLabel string, err error) {
		if errors.Is(err, sms.ErrUnusableRecipient) {
			// An empty or local-format number. There is nobody to text and
			// nothing for anyone to fix, so this is not a warning.
			return
		}
		log.Printf("Warning: could not queue the %s SMS for %s: %v", event, recipientLabel, err)
	}

	roomFor := func() bool { return maxRecipients <= 0 || queued < maxRecipients }

	if s.consent && roomFor() {
		key := fmt.Sprintf("%s:student:%d", keyPrefix, s.id)
		if err := sms.Enqueue(db, event, key, s.phone, studentBody); err != nil {
			recordFailure(fmt.Sprintf("student %d", s.id), err)
		} else {
			queued++
		}
	}

	for _, parent := range s.parents {
		if !roomFor() {
			break
		}
		if !parent.SMSConsent {
			continue
		}
		key := fmt.Sprintf("%s:parent:%d", keyPrefix, parent.ID)
		if err := sms.Enqueue(db, event, key, parent.PhoneNumber, parentBody(s.name)); err != nil {
			recordFailure(fmt.Sprintf("parent %d", parent.ID), err)
		} else {
			queued++
		}
	}

	return queued
}
