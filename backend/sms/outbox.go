package sms

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"school-backend/helpers"
)

// The durable outbox.
//
// WHY SECONDS ARE NEVER SPENT INSIDE AN HTTP REQUEST. Every notification in
// this application happens at the end of a request that has already done its
// real work: a student has been admitted, a payment has been approved. Sending
// the SMS inline would put a phone network on the critical path of that request
// -- a 15-second provider timeout on top of a registration submit, or on top of
// an approval the office is watching -- and a fan-out would multiply it. The
// email transport does block, and that is fine at one message per event; it is
// not fine for a channel that is only ever going to grow.
//
// WHY A TABLE RATHER THAN A GOROUTINE. A buffered channel plus a worker is the
// obvious shape, and it loses every queued message on a redeploy. A row in
// PostgreSQL survives the process, which matters because these notifications
// are about money and admissions. It is also the only place a duplicate can be
// suppressed ACROSS restarts and across instances: two application instances
// share the table, so the UNIQUE constraint below is a real mutual exclusion,
// where an in-process map would be a per-instance one.
//
// WHY THE DEDUPE KEY IS THE POINT. Nothing Brevo documents is an idempotency
// key for this endpoint, so "send it again" and "send a second copy" are the
// same request as far as the provider is concerned. The application therefore
// has to be the thing that refuses to ask twice, and it does that by making the
// identity of a notification -- event, subject, recipient -- a unique key in the
// database. A repeated payment approval, a redelivered webhook, a retried
// handler and two concurrent workers all collide on that key and produce one
// row.

// Outbox row statuses.
const (
	// StatusPending is a notification recorded but not yet attempted, and the
	// status a failed row returns to if it has attempts left.
	StatusPending = "pending"

	// StatusSent means Brevo ACCEPTED the message. It does not mean a handset
	// received it; see the package comment.
	StatusSent = "sent"

	// StatusFailed is terminal. A row reaches it when it has used all its
	// attempts, and it is never picked up again -- see maxAttempts for why the
	// limit exists and why its default is one.
	StatusFailed = "failed"
)

// Environment variables the worker reads.
const (
	envWorkerInterval = "SMS_WORKER_INTERVAL_SECONDS"
	envWorkerBatch    = "SMS_WORKER_BATCH"
	envMaxAttempts    = "SMS_MAX_ATTEMPTS"
)

// Worker defaults.
const (
	// defaultWorkerIntervalSeconds is how often the outbox is swept. Ten
	// seconds is well inside the time a notification stops being useful, and
	// far enough apart that an idle deployment is doing one indexed query per
	// ten seconds and nothing else.
	defaultWorkerIntervalSeconds = 10

	// defaultWorkerBatch bounds how many messages one sweep may attempt. It is
	// the control that stops a backlog from being turned into a burst of
	// unbounded spend the moment the worker starts.
	defaultWorkerBatch = 20

	// defaultMaxAttempts is ONE, and that is a duplicate-suppression decision
	// rather than a reliability one.
	//
	// A failed send is ambiguous. A connection refused, a 401 or a 400 means
	// the message did not go; a timeout means it may well have gone and the
	// answer was lost. Retrying cannot tell those apart, so a retry is a coin
	// flip between "the message finally arrives" and "the family is charged
	// twice and told twice". The school's notifications are not worth that
	// trade: a failed send is logged and dropped, an operator can see it in
	// the table, and nothing about a payment or an admission depends on it.
	//
	// An operator who wants retries can raise this deliberately.
	defaultMaxAttempts = 1
)

// Enqueue records one notification for delivery.
//
// It is what every caller in the application uses; SendSMS is the transport
// underneath it, and there is no reason for a caller to reach past this. The
// call is a single INSERT, so it does not block on the provider and cannot fail
// because a phone network is slow.
//
// dedupeKey is the identity of the notification -- what makes this the same
// notification as one already recorded. It must be stable across retries and
// unique per intended message; see the callers for the shape used.
//
// WHEN SMS IS DISABLED it returns nil without recording anything. That is
// deliberate in both directions: callers keep their existing control flow, and
// nothing accumulates in the table, so switching SMS on later cannot release a
// backlog of messages the school never agreed to pay for.
//
// ErrUnusableRecipient is returned, and nothing is recorded, when the recipient
// cannot be normalised to E.164. The normalisation is done here as well as in
// SendSMS so that an unusable number never enters the table at all -- a row
// that can never succeed is noise in the one place an operator looks for
// problems.
func Enqueue(db *sql.DB, event, dedupeKey, recipient, body string) error {
	if db == nil {
		return errors.New("sms: no database connection")
	}
	if !Enabled() {
		return nil
	}

	event = strings.TrimSpace(event)
	dedupeKey = strings.TrimSpace(dedupeKey)
	body = strings.TrimSpace(body)

	if event == "" || dedupeKey == "" {
		return errors.New("sms: an event name and a dedupe key are required")
	}
	if body == "" {
		return errors.New("sms: the message body is empty")
	}
	if len([]rune(body)) > maxBodyRunes {
		return fmt.Errorf("sms: the message body exceeds %d characters", maxBodyRunes)
	}

	e164, ok := helpers.NormalizePhone(recipient)
	if !ok {
		return ErrUnusableRecipient
	}

	if _, err := db.Exec(`
		INSERT INTO sms_outbox (dedupe_key, event_type, recipient, body)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (dedupe_key) DO NOTHING
	`, dedupeKey, event, e164, body); err != nil {
		return fmt.Errorf("sms: could not queue the notification: %w", err)
	}
	return nil
}

// outboxRow is one pending notification, read in a batch.
type outboxRow struct {
	id        int64
	recipient string
	body      string
	attempts  int
}

// StartWorker runs the outbox drainer until the returned function is called.
//
// When SMS is disabled, or there is no database, no goroutine is started at all
// and the returned function does nothing. That is what makes "SMS is off" a
// property of the running process rather than a check that every caller has to
// remember: there is no worker to poll, and nothing to shut down.
//
// The returned stop function is safe to call more than once and safe to call
// before the worker has finished its first sweep.
func StartWorker(db *sql.DB) func() {
	if db == nil || !Enabled() {
		return func() {}
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once

	go func() {
		defer close(done)
		runWorker(db, stop)
	}()

	return func() {
		once.Do(func() {
			close(stop)
			<-done
		})
	}
}

// runWorker sweeps the outbox until stop is closed.
func runWorker(db *sql.DB, stop <-chan struct{}) {
	interval := workerInterval()
	log.Printf("sms: outbox worker started (interval %s, batch %d, max attempts %d)",
		interval, workerBatch(), maxAttempts())

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// One sweep immediately, so a notification enqueued during the previous
	// process's life is not made to wait a whole interval after a restart.
	drainOnce(db)

	for {
		select {
		case <-stop:
			log.Printf("sms: outbox worker stopped")
			return
		case <-ticker.C:
			drainOnce(db)
		}
	}
}

// drainOnce attempts one bounded batch of pending notifications.
//
// It reads the batch, CLOSES the result set, and only then sends. Holding a
// connection open across a sequence of HTTP requests would tie up a pool
// connection for as long as the provider is slow, which is exactly the failure
// the outbox exists to avoid.
func drainOnce(db *sql.DB) {
	// A configuration problem is not a delivery failure. Checking here, before
	// anything is attempted, leaves the rows pending so that fixing the
	// variable is enough to get them delivered -- rather than burning every
	// row's single attempt on an error the operator is about to correct.
	if _, err := resolveConfig(); err != nil {
		log.Printf("sms: outbox worker is idle: %v", err)
		return
	}

	rows, err := db.Query(`
		SELECT id, recipient, body, attempts
		FROM sms_outbox
		WHERE status = $1
		ORDER BY id
		LIMIT $2
	`, StatusPending, workerBatch())
	if err != nil {
		log.Printf("sms: could not read the outbox: %v", err)
		return
	}

	var pending []outboxRow
	for rows.Next() {
		var r outboxRow
		if err := rows.Scan(&r.id, &r.recipient, &r.body, &r.attempts); err != nil {
			log.Printf("sms: could not read an outbox row: %v", err)
			continue
		}
		pending = append(pending, r)
	}
	if err := rows.Err(); err != nil {
		log.Printf("sms: outbox read failed: %v", err)
	}
	rows.Close()

	for _, r := range pending {
		deliver(db, r)
	}
}

// deliver attempts one notification and records what happened.
func deliver(db *sql.DB, r outboxRow) {
	attempts := r.attempts + 1
	// Claim durably before contacting the provider. A competing worker may
	// have read the same pending row. Failed is also the safe terminal state
	// if this process dies or cannot record the outcome after sending: an
	// ambiguous attempt must not be sent again automatically.
	claim, err := db.Exec(`UPDATE sms_outbox
		SET status = $1, attempts = $2, last_error = $3
		WHERE id = $4 AND status = $5 AND attempts = $6`,
		StatusFailed, attempts, "Delivery outcome unknown; check provider before retrying",
		r.id, StatusPending, r.attempts)
	if err != nil {
		log.Printf("sms: could not claim outbox row %d", r.id)
		return
	}
	if affected, err := claim.RowsAffected(); err != nil || affected != 1 {
		return
	}

	if err := SendSMS(r.recipient, r.body); err != nil {
		status := StatusPending
		if attempts >= maxAttempts() {
			status = StatusFailed
		}
		// The error is safe to log: SendSMS and the transport underneath it
		// are written so that neither the key nor the body can appear here.
		log.Printf("sms: outbox row %d failed on attempt %d/%d: %v",
			r.id, attempts, maxAttempts(), err)
		recordOutcome(db, r.id, status, attempts, err.Error())
		return
	}

	recordOutcome(db, r.id, StatusSent, attempts, "")
}

// recordOutcome writes the result of one attempt back to the row.
//
// A failure to record is logged and swallowed. The alternative -- returning it
// -- would have the worker treat a bookkeeping problem as a delivery problem,
// and the message has already been accepted or refused by then; there is
// nothing left to decide.
func recordOutcome(db *sql.DB, id int64, status string, attempts int, lastErr string) {
	if runes := []rune(lastErr); len(runes) > maxReportedMessageRunes {
		lastErr = string(runes[:maxReportedMessageRunes])
	}

	var sentAt any
	if status == StatusSent {
		sentAt = time.Now()
	}

	if _, err := db.Exec(`
		UPDATE sms_outbox
		SET status = $1, attempts = $2, last_error = $3, sent_at = $4
		WHERE id = $5
	`, status, attempts, lastErr, sentAt, id); err != nil {
		log.Printf("sms: could not record the outcome of outbox row %d: %v", id, err)
	}
}

// workerBatch is how many notifications one sweep may attempt.
func workerBatch() int { return envPositiveInt(envWorkerBatch, defaultWorkerBatch) }

// maxAttempts is how many times one notification may be attempted.
func maxAttempts() int { return envPositiveInt(envMaxAttempts, defaultMaxAttempts) }

// workerInterval is how long the worker waits between sweeps.
func workerInterval() time.Duration {
	return time.Duration(envPositiveInt(envWorkerInterval, defaultWorkerIntervalSeconds)) * time.Second
}

// envPositiveInt reads a positive integer setting, falling back to def and
// saying so when the value is unreadable.
//
// A bad value falls back rather than failing the process, which is the same
// choice email's mailProvider deliberately does not make. The difference is
// what a bad value costs: an unknown MAIL_PROVIDER would silently send mail by
// the wrong route, whereas an unreadable batch size costs nothing but a log
// line and the default.
func envPositiveInt(name string, def int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		log.Printf("sms: %s=%q is not a positive whole number; using %d", name, raw, def)
		return def
	}
	return n
}
