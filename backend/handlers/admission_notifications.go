package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"school-backend/email"
	"school-backend/helpers"
	"school-backend/models"
	"school-backend/services"
)

const (
	notificationWorkerInterval = 5 * time.Minute
	notificationWorkerBatch    = 20
	// The worker stops after this many attempts. The row stays 'failed' and on
	// the office's screen, where it can still be retried by hand.
	notificationMaxAttempts = 6
	notificationBackoffStep = 15 * time.Minute
	notificationErrorMax    = 240
	// outboxMaxAgeDays is how old a queued guardian message may be and still go out on
	// its own. A notice about an admission from weeks ago, delivered without warning, is
	// worse than a delay; an older one waits for the admin to decide. It also covers a
	// service that sat asleep or undeliverable for a long time.
	outboxMaxAgeDays = 14
)

// sendGuardianEmail is the mail seam for the guardian outbox.
var sendGuardianEmail = email.SendEmail

// deliveryOutcome is what one attempt to deliver login details achieved.
type deliveryOutcome int

const (
	deliverySent    deliveryOutcome = iota // delivered, and the password now works
	deliveryFailed                         // the provider refused; recorded for retry
	deliveryNotOwed                        // nothing due: already sent, or being sent right now
)

func truncateForRecord(err error) string {
	text := err.Error()
	if len(text) > notificationErrorMax {
		return text[:notificationErrorMax]
	}
	return text
}

// deliverAdmissionCredentials emails an admitted student their activation link.
//
// IT IS SAFE TO RUN ANY NUMBER OF TIMES.
//
//   - The row lock (SKIP LOCKED) means two callers cannot both send.
//   - A row marked 'sent' is not selected, so a delivered message is not repeated.
//   - The token is written in the same transaction as the 'sent' mark and rolled back
//     if the provider refuses, so a link only exists if it was handed over.
//   - No password is ever generated, stored or changed here, so a retry cannot affect
//     an account that is already in use. One that no longer awaits its first login is
//     simply marked as needing nothing.
//
// The message goes to the student and nobody else. It used to pass through
// NotifyStudentAndParent, which copied it, password included, to a linked parent.
//
// The remaining overlap is a message accepted by the provider followed by a failed
// COMMIT: the link in it does not work, the row stays due, and the next attempt sends
// one that does.
func deliverAdmissionCredentials(ctx context.Context, db *sql.DB, studentID int) (deliveryOutcome, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return deliveryFailed, err
	}
	defer tx.Rollback() //nolint:errcheck

	var student models.Student
	var awaitingFirstLogin bool
	err = tx.QueryRowContext(ctx, `
		SELECT s.id, s.full_name, s.email, s.reg_number, s.class, (s.status = 'active' AND s.is_first_login)
		FROM admission_notifications n
		JOIN students s ON s.id = n.student_id
		WHERE n.student_id = $1 AND n.status <> 'sent'
		FOR UPDATE OF n SKIP LOCKED
	`, studentID).Scan(&student.ID, &student.FullName, &student.Email, &student.RegNumber, &student.Class, &awaitingFirstLogin)
	if errors.Is(err, sql.ErrNoRows) {
		return deliveryNotOwed, nil
	}
	if err != nil {
		return deliveryFailed, err
	}
	if !awaitingFirstLogin {
		if _, err := tx.ExecContext(ctx, `
			UPDATE admission_notifications
			SET status = 'sent', last_error = 'not sent: the account no longer awaits first login', last_attempt_at = NOW()
			WHERE student_id = $1`, studentID); err != nil {
			return deliveryFailed, err
		}
		return deliveryNotOwed, tx.Commit()
	}

	recordFailure := func(sendErr error) (deliveryOutcome, error) {
		log.Printf("event=admission_email_failed student=%d error=%q", studentID, sendErr)
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			log.Printf("admission: rollback for student %d failed: %v", studentID, err)
		}
		if _, err := db.ExecContext(context.WithoutCancel(ctx), `
			UPDATE admission_notifications
			SET status = 'failed', attempts = attempts + 1, last_error = $1, last_attempt_at = NOW(),
			    next_attempt_at = NOW() + ($2 * (attempts + 1)) * INTERVAL '1 second'
			WHERE student_id = $3
		`, truncateForRecord(sendErr), int(notificationBackoffStep.Seconds()), studentID); err != nil {
			log.Printf("admission: could not record the failed delivery for student %d: %v", studentID, err)
		}
		return deliveryFailed, sendErr
	}

	link, err := issueActivationLink(ctx, tx, helpers.RoleStudent, strconv.Itoa(studentID), "admission")
	if err != nil {
		return recordFailure(err)
	}
	body := fmt.Sprintf(
		"Dear %s,\n\nYour registration has been approved.\n"+
			"Reg Number: %s\nClass: %s\n\n%s\n\nRegards,\nRichsteve Academy",
		student.FullName, student.RegNumber, student.Class, activationInstructions(link),
	)
	if sendErr := sendAccountEmail(strings.TrimSpace(student.Email), "Registration approved: activate your account", body); sendErr != nil {
		return recordFailure(sendErr)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE admission_notifications
		SET status = 'sent', attempts = attempts + 1, last_error = '', last_attempt_at = NOW(), sent_at = NOW()
		WHERE student_id = $1
	`, studentID); err != nil {
		return deliveryFailed, err
	}
	if err := tx.Commit(); err != nil {
		return deliveryFailed, err
	}
	return deliverySent, nil
}

// admissionNotification is one row of the office's undelivered-login-details list.
type admissionNotification struct {
	StudentID     int        `json:"student_id"`
	FullName      string     `json:"full_name"`
	RegNumber     string     `json:"reg_number"`
	Email         string     `json:"email"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	LastError     string     `json:"last_error"`
	LastAttemptAt *time.Time `json:"last_attempt_at"`
}

// ListUndeliveredNotifications shows the office every admitted student who has not
// received their login details, so a failure cannot go unnoticed.
func (h *StudentRegistrationHandler) ListUndeliveredNotifications(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT n.student_id, s.full_name, s.reg_number, s.email, n.status, n.attempts, n.last_error, n.last_attempt_at
		FROM admission_notifications n
		JOIN students s ON s.id = n.student_id
		WHERE n.status <> 'sent'
		ORDER BY n.created_at ASC
	`)
	if err != nil {
		log.Printf("admission: listing undelivered notifications failed: %v", err)
		writeJSONError(w, http.StatusServiceUnavailable, "Could not load undelivered login details")
		return
	}
	defer rows.Close()
	list := make([]admissionNotification, 0)
	for rows.Next() {
		var n admissionNotification
		var last sql.NullTime
		if err := rows.Scan(&n.StudentID, &n.FullName, &n.RegNumber, &n.Email, &n.Status, &n.Attempts, &n.LastError, &last); err != nil {
			log.Printf("admission: scanning a notification failed: %v", err)
			writeJSONError(w, http.StatusServiceUnavailable, "Could not load undelivered login details")
			return
		}
		if last.Valid {
			t := last.Time
			n.LastAttemptAt = &t
		}
		list = append(list, n)
	}
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Could not load undelivered login details")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}

// ResendCredentials is the office's manual retry. It has the same guarantees as
// every other attempt, because it is the same function.
func (h *StudentRegistrationHandler) ResendCredentials(w http.ResponseWriter, r *http.Request) {
	studentID, ok := parseStudentIDParam(w, r)
	if !ok {
		return
	}
	outcome, err := deliverAdmissionCredentials(r.Context(), h.DB, studentID)
	switch outcome {
	case deliverySent:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"message": "Activation link sent. Any earlier link for this student no longer works.",
		})
	case deliveryNotOwed:
		writeJSONError(w, http.StatusConflict, "There is nothing to resend: the login details were already delivered, or are being sent now.")
	default:
		log.Printf("admission: resend for student %d failed: %v", studentID, err)
		writeJSONError(w, http.StatusBadGateway, "The email could not be sent. The student stays admitted; please check the email settings and try again.")
	}
}

// StartNotificationWorker retries undelivered login details and drains the guardian
// outbox, using nothing but PostgreSQL. It returns a stop function.
func StartNotificationWorker(db *sql.DB) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(notificationWorkerInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runNotificationPass(ctx, db)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

// runNotificationPass does one sweep. A pass that fails is logged and the next
// tick tries again, which also covers a server that restarted mid-delivery.
func runNotificationPass(ctx context.Context, db *sql.DB) {
	// Student login emails are retired. Historical notification rows stay intact.
	// Never deliver a withdrawn announcement, a revoked link or changed address.
	if _, err := db.ExecContext(ctx, `UPDATE parent_email_outbox SET release_state='suppressed',hold_reason='result publication or parent access changed' WHERE result_parent_id IS NOT NULL AND status IN ('pending','failed') AND release_state<>'suppressed' AND NOT (`+services.ValidResultEmail+`)`); err != nil {
		log.Printf("result email eligibility check failed: %v", err)
	}
	holdStaleOutboxMessages(ctx, db)
	drainGuardianOutbox(ctx, db)
}

// holdStaleOutboxMessages moves old messages to the admin's review instead of sending
// them. A message the admin has already reviewed is not held again.
func holdStaleOutboxMessages(ctx context.Context, db *sql.DB) {
	result, err := db.ExecContext(ctx, `
		UPDATE parent_email_outbox
		SET release_state = 'held', hold_reason = 'waited too long to be sent automatically'
		WHERE status = 'pending' AND release_state = 'released' AND reviewed_at IS NULL
		  AND created_at < NOW() - ($1 * INTERVAL '1 day')
	`, outboxMaxAgeDays)
	if err != nil {
		if !isMissingSchema(err) {
			log.Printf("event=notification_worker_error stage=hold_stale error=%q", err)
		}
		return
	}
	if held, _ := result.RowsAffected(); held > 0 {
		log.Printf("event=notifications_held count=%d reason=stale", held)
	}
}

func retryDueAdmissions(ctx context.Context, db *sql.DB) {
	rows, err := db.QueryContext(ctx, `
		SELECT student_id FROM admission_notifications
		WHERE status <> 'sent' AND attempts < $1 AND next_attempt_at <= NOW()
		ORDER BY next_attempt_at
		LIMIT $2
	`, notificationMaxAttempts, notificationWorkerBatch)
	if err != nil {
		if !isMissingSchema(err) {
			log.Printf("notification worker: reading due admissions failed: %v", err)
		}
		return
	}
	var due []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			log.Printf("notification worker: %v", err)
			break
		}
		due = append(due, id)
	}
	rows.Close()
	for _, id := range due {
		if ctx.Err() != nil {
			return
		}
		if _, err := deliverAdmissionCredentials(ctx, db, id); err != nil {
			log.Printf("event=notification_worker_error stage=admission student=%d error=%q", id, err)
		}
	}
}

// drainGuardianOutbox delivers the guardian messages ApproveStudent queues. Until this
// existed nothing read that table. Only messages released for delivery are read, so the
// backlog held by migration 036 stays put until the admin decides. A row is locked while
// it is sent, so two passes cannot send it twice.
func drainGuardianOutbox(ctx context.Context, db *sql.DB) {
	for i := 0; i < notificationWorkerBatch; i++ {
		if ctx.Err() != nil {
			return
		}
		if more := deliverOneOutboxMessage(ctx, db); !more {
			return
		}
	}
}

func deliverOneOutboxMessage(ctx context.Context, db *sql.DB) bool {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		log.Printf("notification worker: %v", err)
		return false
	}
	defer tx.Rollback() //nolint:errcheck

	var id int64
	var attempts int
	var resultClass, resultSession, resultTerm, resultParent, resultPupil sql.NullInt64
	var to, subject, body string
	err = tx.QueryRowContext(ctx, `
		SELECT id, attempts, recipient_email, subject, body, result_class_id,result_session_id,result_term_id,result_parent_id,student_id FROM parent_email_outbox
		WHERE status = 'pending' AND release_state = 'released' AND next_attempt_at <= NOW()
        AND (result_parent_id IS NULL OR (`+services.ValidResultEmail+`))
		ORDER BY created_at
		LIMIT 1
		FOR UPDATE SKIP LOCKED
	`).Scan(&id, &attempts, &to, &subject, &body, &resultClass, &resultSession, &resultTerm, &resultParent, &resultPupil)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) && !isMissingSchema(err) {
			log.Printf("notification worker: reading the guardian outbox failed: %v", err)
		}
		return false
	}

	if resultParent.Valid {
		// The office locks the review before suppressing outbox rows. NOWAIT
		// avoids reversing that lock order: if withdrawal already started,
		// abandon this delivery rather than deadlocking or sending stale mail.
		var reviewStatus string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM class_result_reviews WHERE class_id=$1 AND session_id=$2 AND term_id=$3 FOR SHARE NOWAIT`, resultClass.Int64, resultSession.Int64, resultTerm.Int64).Scan(&reviewStatus); err != nil {
			return false
		}
		var parentID, linkID int
		if err := tx.QueryRowContext(ctx, `SELECT id FROM parents WHERE id=$1 FOR SHARE NOWAIT`, resultParent.Int64).Scan(&parentID); err != nil {
			return false
		}
		if err := tx.QueryRowContext(ctx, `SELECT student_id FROM parent_children WHERE parent_id=$1 AND student_id=$2 FOR SHARE NOWAIT`, resultParent.Int64, resultPupil.Int64).Scan(&linkID); err != nil {
			return false
		}
		var eligible bool
		if err := tx.QueryRowContext(ctx, `SELECT `+services.ValidResultEmail+` FROM parent_email_outbox WHERE id=$1`, id).Scan(&eligible); err != nil {
			return false
		}
		if !eligible {
			if _, err := tx.ExecContext(ctx, `UPDATE parent_email_outbox SET release_state='suppressed',hold_reason='publication or parent access changed before delivery' WHERE id=$1`, id); err != nil {
				return false
			}
			return tx.Commit() == nil
		}
		// Share locks remain through the bounded provider call. Withdrawal and
		// relationship revocation serialize with a send already in flight.
	}

	if sendErr := sendGuardianEmail(strings.TrimSpace(to), subject, body); sendErr != nil {
		status := "pending"
		if attempts+1 >= notificationMaxAttempts {
			status = "failed"
		}
		log.Printf("event=guardian_email_failed id=%d attempt=%d final=%t error=%q", id, attempts+1, status == "failed", sendErr)
		if _, err := tx.ExecContext(ctx, `
			UPDATE parent_email_outbox
			SET status = $1, attempts = attempts + 1, last_error = $2,
			    next_attempt_at = NOW() + ($3 * (attempts + 1)) * INTERVAL '1 second'
			WHERE id = $4`,
			status, truncateForRecord(sendErr), int(notificationBackoffStep.Seconds()), id); err != nil {
			log.Printf("notification worker: %v", err)
			return false
		}
		_ = tx.Commit()
		// Stop this pass: the provider is failing, and the next tick is soon enough.
		return false
	}
	if _, err := tx.ExecContext(ctx, `UPDATE parent_email_outbox SET status = 'sent', attempts = attempts + 1, last_error = '', sent_at = NOW() WHERE id = $1`, id); err != nil {
		log.Printf("notification worker: %v", err)
		return false
	}
	if err := tx.Commit(); err != nil {
		log.Printf("notification worker: %v", err)
		return false
	}
	return true
}
