package sms

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// The outbox is where the application decides what a "duplicate" is, and these
// tests are about that decision rather than about SQL.
//
// sqlmock stands in for PostgreSQL so the statements and their arguments can be
// asserted exactly -- which recipient, which dedupe key, which status -- without
// a database. The one thing it cannot check is the schema, so the last test in
// this file reads migrations/023_sms_notifications.sql and holds the Go code to
// it: an ON CONFLICT clause is only valid against a column that is actually
// unique, and getting that wrong fails at runtime on the first approval.

// newMockDB returns a mocked database and the mock that drives it.
func newMockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create the mock database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, mock
}

// captureJSON decodes a request body into dst, ignoring failures: these tests
// assert on what was captured, and a body that did not decode shows up as the
// zero value.
func captureJSON(r *http.Request, dst interface{}) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	_ = json.Unmarshal(body, dst)
}

// TestEnqueueWhileDisabledRecordsNothing is the test for the property that makes
// switching SMS on later safe: nothing accumulates while it is off.
//
// If Enqueue wrote rows while disabled, then enabling SMS would release a backlog
// of messages the school never agreed to pay for, in one burst, at the first
// worker sweep. The assertion is therefore not merely "no row was written" but
// "no statement of any kind reached the database".
func TestEnqueueWhileDisabledRecordsNothing(t *testing.T) {
	t.Setenv(envEnabled, "")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")

	db, mock := newMockDB(t)

	if err := Enqueue(db, "payment_approved", "payment_approved:1:student:1",
		"08031234567", "A message."); err != nil {
		t.Fatalf("Enqueue while disabled returned %v, want nil; a disabled transport is the "+
			"configured state, not a failure", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Enqueue wrote to the database while SMS was disabled: %v", err)
	}
}

// TestEnqueueValidatesBeforeWriting covers the inputs that must never reach the
// table.
//
// A row that can never succeed is noise in the one place an operator looks for
// problems, so the recipient is normalised HERE as well as in SendSMS -- an
// unusable number never becomes a row at all.
func TestEnqueueValidatesBeforeWriting(t *testing.T) {
	cases := []struct {
		name     string
		event    string
		key      string
		phone    string
		body     string
		wantSent bool // ErrUnusableRecipient rather than a plain error
	}{
		{name: "no event name", event: "", key: "k", phone: "08031234567", body: "b"},
		{name: "no dedupe key", event: "e", key: "", phone: "08031234567", body: "b"},
		{name: "no body", event: "e", key: "k", phone: "08031234567", body: ""},
		{name: "body over the limit", event: "e", key: "k", phone: "08031234567",
			body: strings.Repeat("a", maxBodyRunes+1)},
		{name: "unusable recipient", event: "e", key: "k", phone: "not a number", body: "b", wantSent: true},
		{name: "empty recipient", event: "e", key: "k", phone: "", body: "b", wantSent: true},
		{name: "ambiguous recipient", event: "e", key: "k", phone: "8012345678", body: "b", wantSent: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envEnabled, "true")
			t.Setenv(envAPIKey, "xkeysib-sms-test-key")
			t.Setenv(envSender, "Richsteve")

			db, mock := newMockDB(t)

			err := Enqueue(db, tc.event, tc.key, tc.phone, tc.body)
			if err == nil {
				t.Fatal("Enqueue accepted input it must refuse")
			}
			if got := errors.Is(err, ErrUnusableRecipient); got != tc.wantSent {
				t.Errorf("ErrUnusableRecipient = %v, want %v (error: %v)", got, tc.wantSent, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("Enqueue wrote to the database for input it refused: %v", err)
			}
		})
	}
}

// TestEnqueueWithoutADatabaseIsAnError catches the programming mistake rather
// than the deployment one: a nil connection means a caller was built wrong, and
// silently discarding a notification would hide it.
func TestEnqueueWithoutADatabaseIsAnError(t *testing.T) {
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")

	if err := Enqueue(nil, "e", "k", "08031234567", "b"); err == nil {
		t.Error("Enqueue(nil, ...) returned nil")
	}
}

// TestEnqueueWritesTheNormalisedRecipientAndASuppressingConflictClause pins what
// actually lands in the table.
//
// Three things at once, because they are the same sentence: the recipient is
// stored in the E.164 form the provider needs, the event and dedupe key survive
// verbatim so an operator can read the table, and the INSERT carries ON CONFLICT
// DO NOTHING -- which is the duplicate suppression itself.
func TestEnqueueWritesTheNormalisedRecipientAndASuppressingConflictClause(t *testing.T) {
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")

	db, mock := newMockDB(t)
	mock.ExpectExec("INSERT INTO sms_outbox").
		WithArgs("registration_received:student:7", "registration_received", "+2348031234567", "A message.").
		WillReturnResult(sqlmock.NewResult(1, 1))

	// The ON CONFLICT clause itself is not asserted here: sqlmock matches the
	// statement as a substring, so a test of the clause here would pass against a
	// statement that had lost it. TestTheMigrationAgreesWithTheOnConflictClause
	// reads the statement out of outbox.go and checks it alongside the schema
	// that makes it valid, which is the stronger check.
	if err := Enqueue(db, "registration_received", "registration_received:student:7",
		"08031234567", "A message."); err != nil {
		t.Fatalf("Enqueue returned %v, want nil", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("the INSERT did not match what was expected: %v", err)
	}
}

// TestEnqueueCollidingOnTheDedupeKeyIsNotAnError is the behaviour a duplicate
// produces.
//
// ON CONFLICT DO NOTHING affects zero rows, and the driver reports that as a
// perfectly ordinary success. This test exists because the tempting "improvement"
// is to check RowsAffected and report an error when it is zero -- which would
// turn the SUCCESS of duplicate suppression into a failure that a caller logs,
// on exactly the repeated-approval path the suppression was written for.
func TestEnqueueCollidingOnTheDedupeKeyIsNotAnError(t *testing.T) {
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")

	db, mock := newMockDB(t)
	mock.ExpectExec("INSERT INTO sms_outbox").
		WithArgs("payment_approved:412:student:7", "payment_approved", "+2348031234567", "A receipt.").
		WillReturnResult(sqlmock.NewResult(0, 0)) // nothing inserted: the key already existed

	if err := Enqueue(db, "payment_approved", "payment_approved:412:student:7",
		"08031234567", "A receipt."); err != nil {
		t.Fatalf("Enqueue returned %v when the dedupe key already existed; a suppressed "+
			"duplicate is the intended outcome, not an error", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// TestStartWorkerIsANoOpWhenDisabled is the test for the promise that a
// deployment which has not opted in has no background work at all.
//
// The returned function must be safe to call regardless -- main.go defers it
// unconditionally -- so this checks both that nothing was started and that the
// stop function does not block or panic.
func TestStartWorkerIsANoOpWhenDisabled(t *testing.T) {
	t.Setenv(envEnabled, "")

	stop := StartWorker(nil)
	stop()
	stop() // calling it twice must also be safe
}

// TestStartWorkerIsANoOpWithoutADatabase covers the same promise from the other
// side: enabled, but no connection.
func TestStartWorkerIsANoOpWithoutADatabase(t *testing.T) {
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")

	stop := StartWorker(nil)
	stop()
}

// TestDrainOnceDeliversAPendingRowAndMarksItSent is the end-to-end shape of one
// sweep: read a bounded batch, close the result set, send, record.
//
// The status written back is StatusSent, whose stated meaning is "Brevo accepted
// it" and deliberately not "a handset received it".
func TestDrainOnceDeliversAPendingRowAndMarksItSent(t *testing.T) {
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")
	t.Setenv(envMaxAttempts, "")

	var sent brevoSMSRequest
	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
		captureJSON(r, &sent)
		w.WriteHeader(http.StatusCreated)
	})

	db, mock := newMockDB(t)
	mock.ExpectQuery("SELECT id, recipient, body, attempts").
		WithArgs(StatusPending, defaultWorkerBatch).
		WillReturnRows(sqlmock.NewRows([]string{"id", "recipient", "body", "attempts"}).
			AddRow(7, "+2348031234567", "A receipt.", 0))
	mock.ExpectExec("UPDATE sms_outbox").
		WithArgs(StatusFailed, 1, sqlmock.AnyArg(), int64(7), StatusPending, 0).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE sms_outbox").
		WithArgs(StatusSent, 1, "", sqlmock.AnyArg(), int64(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	drainOnce(db)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("the sweep did not do what it must: %v", err)
	}
	if sent.Recipient != "+2348031234567" || sent.Content != "A receipt." {
		t.Errorf("the wrong message was sent: %+v", sent)
	}
}

// TestDrainOnceMarksAFailedRowTerminalAtTheAttemptLimit covers the default
// policy: one attempt, then terminal.
//
// A failed send is ambiguous -- a timeout may mean the message arrived and the
// answer was lost -- and nothing Brevo documents is an idempotency key for this
// endpoint, so a retry is a coin flip between "it finally goes" and "the family
// is charged for and told twice". The row is marked FAILED rather than left
// pending, which is what makes that a decision instead of an accident.
func TestDrainOnceMarksAFailedRowTerminalAtTheAttemptLimit(t *testing.T) {
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "xkeysib-sms-test-key")
	t.Setenv(envSender, "Richsteve")
	t.Setenv(envMaxAttempts, "")

	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"invalid_parameter","message":"Sender not registered"}`))
	})

	db, mock := newMockDB(t)
	mock.ExpectQuery("SELECT id, recipient, body, attempts").
		WithArgs(StatusPending, defaultWorkerBatch).
		WillReturnRows(sqlmock.NewRows([]string{"id", "recipient", "body", "attempts"}).
			AddRow(9, "+2348031234567", "A receipt.", 0))
	mock.ExpectExec("UPDATE sms_outbox").
		WithArgs(StatusFailed, 1, sqlmock.AnyArg(), int64(9), StatusPending, 0).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE sms_outbox").
		WithArgs(StatusFailed, 1, sqlmock.AnyArg(), nil, int64(9)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	drainOnce(db)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("a failed send was not recorded as terminal: %v", err)
	}
}

// TestDrainOnceLeavesRowsPendingWhenConfigurationIsMissing is the test for the
// difference between a configuration problem and a delivery failure.
//
// Checking the configuration BEFORE anything is attempted means fixing the
// variable is enough to get the rows delivered. The alternative -- attempting
// each row and letting it fail -- would burn every row's single attempt on an
// error the operator is about to correct.
func TestDrainOnceLeavesRowsPendingWhenConfigurationIsMissing(t *testing.T) {
	t.Setenv(envEnabled, "true")
	t.Setenv(envAPIKey, "") // the fault
	t.Setenv(envSender, "Richsteve")

	var hits int64
	withBrevoSMServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusCreated)
	})

	db, mock := newMockDB(t)
	// No ExpectQuery and no ExpectExec: the sweep must not touch the table at
	// all. Any statement would fail ExpectationsWereMet and any unanticipated
	// statement would fail the mock itself.

	drainOnce(db)

	if hits != 0 {
		t.Errorf("a sweep with missing configuration reached the provider %d time(s)", hits)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a sweep with missing configuration touched the database: %v", err)
	}
}

// TestWorkerSettingsFallBackOnUnreadableValues covers the parsing of the three
// tuning variables.
//
// A bad value falls back to the default rather than failing the process, which
// is the opposite of the choice mailProvider makes for an unknown MAIL_PROVIDER.
// The difference is what a bad value costs: an unknown provider would silently
// send mail by the wrong route, whereas an unreadable batch size costs nothing
// but a log line.
func TestWorkerSettingsFallBackOnUnreadableValues(t *testing.T) {
	cases := []struct {
		value string
		want  int
	}{
		{"", defaultWorkerBatch},
		{"5", 5},
		{"0", defaultWorkerBatch},
		{"-3", defaultWorkerBatch},
		{"not a number", defaultWorkerBatch},
		{"3.5", defaultWorkerBatch},
		{" 7 ", 7},
	}

	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			t.Setenv(envWorkerBatch, tc.value)
			if got := workerBatch(); got != tc.want {
				t.Errorf("workerBatch() with %s=%q = %d, want %d", envWorkerBatch, tc.value, got, tc.want)
			}
		})
	}
}

// TestMaxAttemptsDefaultsToTheDuplicateSuppressingValue pins the default that
// the comment on defaultMaxAttempts argues for. It is one, and a change to it is
// a spending decision that should have to break a test.
func TestMaxAttemptsDefaultsToTheDuplicateSuppressingValue(t *testing.T) {
	t.Setenv(envMaxAttempts, "")
	if got := maxAttempts(); got != 1 {
		t.Errorf("the default attempt limit is %d, want 1 -- see defaultMaxAttempts", got)
	}
}

// TestTheMigrationAgreesWithTheOnConflictClause holds the Go code and the SQL
// together, because nothing else can.
//
// `INSERT ... ON CONFLICT (dedupe_key) DO NOTHING` is only valid against a column
// that is actually UNIQUE. If the migration were changed to a plain index -- or
// renamed the column, or dropped it -- the Go code would still compile, the tests
// using the mock would still pass, and the first payment approval in production
// would fail with "there is no unique or exclusion constraint matching the ON
// CONFLICT specification". This test is the only place the two are compared.
func TestTheMigrationAgreesWithTheOnConflictClause(t *testing.T) {
	source, err := os.ReadFile("outbox.go")
	if err != nil {
		t.Fatalf("read outbox.go: %v", err)
	}
	sourceText := string(source)

	if !strings.Contains(sourceText, "ON CONFLICT (dedupe_key) DO NOTHING") {
		t.Fatal("outbox.go no longer suppresses duplicates with ON CONFLICT (dedupe_key) DO NOTHING; " +
			"if the clause was changed, this test must be changed with it")
	}

	migration, err := os.ReadFile(filepath.Join("..", "migrations", "023_sms_notifications.sql"))
	if err != nil {
		t.Fatalf("read the SMS migration: %v", err)
	}
	migrationText := string(migration)

	// The exact constraint the ON CONFLICT clause resolves against.
	if !strings.Contains(migrationText, "dedupe_key  TEXT NOT NULL UNIQUE") {
		t.Error("the migration no longer declares dedupe_key as UNIQUE, so the ON CONFLICT clause " +
			"in outbox.go would fail at runtime on the first notification")
	}
	if !strings.Contains(migrationText, "CREATE TABLE IF NOT EXISTS sms_outbox") {
		t.Error("the migration no longer creates the sms_outbox table")
	}
	// The statuses the Go code writes must be the ones the CHECK constraint
	// allows, or every write-back fails.
	for _, status := range []string{StatusPending, StatusSent, StatusFailed} {
		if !strings.Contains(migrationText, "'"+status+"'") {
			t.Errorf("the migration's status CHECK constraint does not allow %q", status)
		}
	}
	// Consent, and the default that makes opting in an act rather than an
	// assumption. Whitespace is collapsed first so that aligning the two
	// statements in the migration does not break this check.
	flat := strings.Join(strings.Fields(migrationText), " ")
	for _, table := range []string{"students", "parents"} {
		want := "ALTER TABLE " + table + " ADD COLUMN IF NOT EXISTS sms_consent BOOLEAN NOT NULL DEFAULT FALSE;"
		if !strings.Contains(flat, want) {
			t.Errorf("the migration does not add a consent column defaulting to FALSE to %s; "+
				"an additive default of TRUE would text every existing row", table)
		}
	}
}
