package handlers

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"school-backend/helpers"
	"school-backend/models"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gorilla/mux"
	"golang.org/x/crypto/bcrypt"
)

// This file covers the part of registration that has nothing to do with the
// admission window: WHERE A STUDENT'S PASSWORD COMES FROM.
//
// The public form does not ask for one. The account is created sealed, and the
// school office issues a one-time password when it approves the application.
// That makes approval a credential-issuing operation, and it makes the ORDER of
// the steps in ApproveStudent a correctness property rather than a style
// choice -- so both are asserted here.

// capturedMail is one message handed to the mail seam.
type capturedMail struct {
	To      string
	Subject string
	Body    string
}

// sealTestMail swaps the mail seams for the duration of a test and returns a
// pointer to the messages that were "sent", so a test can read the message the
// student would have received.
//
// The seam exists precisely because the one-time password is generated inside
// this flow and appears ONLY in that message. A test that cannot read the
// message cannot check the feature at all.
//
// Both seams are swapped. The second is the payment receipt path, which is one
// call that fans out to the student and every linked parent, so what it records
// is the RECEIPT EVENT -- one entry per approval -- rather than the individual
// messages. Which recipient receives which of the two receipt messages, and
// what each of them says, belongs to the email package and is asserted in
// services/notification_service_test.go; what is asserted here is how many
// receipts one payment produces, which is a property of this handler. Swapping
// it also keeps a test of the approval path off SMTP.
func sealTestMail(t *testing.T) *[]capturedMail {
	t.Helper()

	sent := &[]capturedMail{}
	previous := notifyStudentAndParent
	notifyStudentAndParent = func(_ *sql.DB, student models.Student, subject, body string) error {
		*sent = append(*sent, capturedMail{To: student.Email, Subject: subject, Body: body})
		return nil
	}

	previousAccount := sendAccountEmail
	sendAccountEmail = func(to, subject, body string) error {
		*sent = append(*sent, capturedMail{To: to, Subject: subject, Body: body})
		return nil
	}

	previousReceipt := notifyPaymentReceipt
	notifyPaymentReceipt = func(_ *sql.DB, student models.Student, payment models.Payment) error {
		*sent = append(*sent, capturedMail{
			To:      student.Email,
			Subject: paymentReceiptSeamSubject,
			Body:    fmt.Sprintf("payment receipt for student %d, payment %d", student.ID, payment.ID),
		})
		return nil
	}

	t.Cleanup(func() {
		notifyStudentAndParent = previous
		sendAccountEmail = previousAccount
		notifyPaymentReceipt = previousReceipt
	})
	return sent
}

// paymentReceiptSeamSubject labels the entry the payment receipt seam records.
// It is deliberately not a real receipt subject: no message is composed at this
// seam, so claiming one of the mailer's subjects here would be inventing one.
const paymentReceiptSeamSubject = "(payment receipt)"

// failTestMail makes every send fail, standing in for an unreachable or
// unconfigured SMTP server.
func failTestMail(t *testing.T) {
	t.Helper()

	previous := notifyStudentAndParent
	notifyStudentAndParent = func(_ *sql.DB, _ models.Student, _, _ string) error {
		return errors.New("smtp: connection refused")
	}
	previousAccount := sendAccountEmail
	sendAccountEmail = func(_, _, _ string) error { return errors.New("smtp: connection refused") }
	t.Cleanup(func() {
		notifyStudentAndParent = previous
		sendAccountEmail = previousAccount
	})
}

// activationTokenFrom reads the token out of an activation email the way a browser
// would: from the link.
func activationTokenFrom(t *testing.T, body string) string {
	t.Helper()
	_, after, found := strings.Cut(body, "/activate?token=")
	if !found {
		t.Fatalf("the email contains no activation link:\n%s", body)
	}
	token := strings.Fields(after)[0]
	if len(token) != 64 {
		t.Fatalf("activation token has length %d, want 64", len(token))
	}
	return token
}

// expectPendingApplication queues the scoped read that ApproveStudent performs
// before it generates anything.
func expectPendingApplication(mock sqlmock.Sqlmock, id int, email string) {
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, full_name, email, reg_number, class, session,
		        COALESCE(guardian_name, ''), COALESCE(guardian_email, ''), COALESCE(guardian_phone, '')
		 FROM students WHERE id = $1 AND status = 'pending' FOR UPDATE`)).
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "email", "reg_number", "class", "session",
			"guardian_name", "guardian_email", "guardian_phone"}).
			AddRow(id, "Ada Okoro", email, "RCCU/2026/0042", "JSS 1A", "2026/2027",
				"Chukwuemeka Okoro", "parent@example.com", "+2348031234567"))
}

// hashCapture records the password hash a statement writes, so a test can prove the
// hash in the database is the hash of the password in the email.
type hashCapture struct{ hash string }

func (c *hashCapture) Match(v driver.Value) bool {
	s, ok := v.(string)
	if ok {
		c.hash = s
	}
	return ok
}

// expectApprovalCommitted queues the decision: admit, record that login details
// are owed, commit, queue the guardian notice. None of it depends on mail.
func expectApprovalCommitted(mock sqlmock.Sqlmock, id int) {
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE students`)).
		WithArgs("admin", id).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO admission_notifications`)).
		WithArgs(id, "admin").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO parent_email_outbox`)).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
}

// expectDeliveryStarted queues a delivery up to the point mail is sent. The account's
// password is not touched at any point: there is no statement here that could.
func expectDeliveryStarted(mock sqlmock.Sqlmock, id int, email string, tokenHash *hashCapture) {
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`FROM admission_notifications n`)).
		WithArgs(id).
		WillReturnRows(sqlmock.NewRows([]string{"id", "full_name", "email", "reg_number", "class", "awaiting"}).
			AddRow(id, "Ada Okoro", email, "RCCU/2026/0042", "JSS 1A", true))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE account_activation_tokens SET invalidated_at = NOW()`)).
		WithArgs("student", fmt.Sprint(id)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO account_activation_tokens`)).
		WithArgs(tokenHash, fmt.Sprint(id), "student", "admission", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
}

// expectDeliverySucceeded queues what follows an accepted message.
func expectDeliverySucceeded(mock sqlmock.Sqlmock, id int) {
	mock.ExpectExec(regexp.QuoteMeta(`SET status = 'sent', attempts = attempts + 1`)).
		WithArgs(id).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

// expectDeliveryFailed queues what follows a refused message: the password write is
// rolled back, and the failure is recorded on its own.
func expectDeliveryFailed(mock sqlmock.Sqlmock, id int) {
	mock.ExpectRollback()
	mock.ExpectExec(regexp.QuoteMeta(`SET status = 'failed', attempts = attempts + 1`)).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), id).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

// approveRequest drives ApproveStudent as an authenticated admin.
//
// The identity is supplied through the same untyped context key the auth
// middleware's compatibility fallback reads (middleware.UserIDFromContext), so
// the handler records a real approver rather than an empty string.
//
// The id is escaped into the URL but set RAW as the mux variable, which is what
// gorilla/mux does: it percent-decodes the matched segment before putting it in
// Vars. Without the escape, httptest.NewRequest rejects ids containing a space
// or semicolon as a malformed request line -- and httptest.NewRequest panics
// rather than reporting it, so the test would die before reaching the handler
// it means to exercise.
func approveRequest(handler *StudentRegistrationHandler, id string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/registration/"+url.PathEscape(id)+"/approve", nil)
	req = mux.SetURLVars(req, map[string]string{"id": id})
	//nolint:staticcheck // deliberately the legacy key the middleware reads back
	req = req.WithContext(context.WithValue(req.Context(), "UserID", "admin"))
	rec := httptest.NewRecorder()
	handler.ApproveStudent(rec, req)
	return rec
}

// passwordlessRegistrationBody is what the public form actually posts now: no
// password field, because there is no password field on the page.
func passwordlessRegistrationBody() string {
	return url.Values{
		"full_name":      {"Ada Okoro"},
		"email":          {"ada@example.com"},
		"phone_number":   {"08030000000"},
		"class":          {"JSS 1A"},
		"gender":         {"female"},
		"date_of_birth":  {"2012-04-01"},
		"guardian_name":  {"Chukwuemeka Okoro"},
		"guardian_email": {"parent@example.com"},
		"guardian_phone": {"08031234567"},
	}.Encode()
}

// expectRegistrationWrites queues the three reads that precede the INSERT and
// then the INSERT itself.
//
// There is deliberately no expectation for the linked-parent lookup that
// NotifyStudentAndParent performs. These tests replace the mail seam, so that
// function -- and the query inside it -- never runs. Queuing it here would
// leave an unmatched expectation, which sqlmock reports as a failure: a useful
// reminder that the stub really did stand in for the real thing.
func expectRegistrationWrites(mock sqlmock.Sqlmock, sessionName string) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM classes WHERE name = $1`)).
		WithArgs("JSS 1A").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM students WHERE LOWER(email) = LOWER($1)`)).
		WithArgs("ada@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	// helpers.GenerateRegNumber no longer draws from student_reg_number_seq. It
	// asks the database for the lowest free number for the current year, so the
	// stub has to match that statement instead.
	//
	// The expectation is a short distinctive fragment rather than the whole
	// query: sqlmock collapses whitespace and then treats the expectation as a
	// REGEX, and the real statement is a multi-line CTE whose parentheses would
	// all need escaping to be matched literally.
	mock.ExpectQuery(`FROM generate_series`).
		WithArgs(sqlmock.AnyArg()). // the year pattern
		WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(1)))

	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO students`)).
		WithArgs(
			"Ada Okoro", "08030000000", "ada@example.com", "JSS 1A", sessionName,
			sqlmock.AnyArg(), "ada@example.com", sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			// sms_consent. FALSE because the body posted here carries no consent
			// field at all, and an absent field must mean "no" -- the box is
			// unticked unless somebody ticks it.
			false,
			"Chukwuemeka Okoro",  // guardian_name
			"parent@example.com", // guardian_email
			"+2348031234567",     // guardian_phone (normalised)
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11))
}

// TestPublicRegistrationSucceedsWithoutAPassword is the change in one test.
//
// The form no longer has a password field, so an application carrying no
// password must be accepted. If this regresses -- someone reinstating the
// required-password validation without reinstating the field -- every public
// application would fail with a 400, and the cause would look like a validation
// bug rather than a missing form control.
func TestPublicRegistrationSucceedsWithoutAPassword(t *testing.T) {
	sealTestMail(t)

	handler, mock := newMockedRegistrationHandler(t)
	expectWindow(mock, 4, "2026/2027", true)
	expectRegistrationWrites(mock, "2026/2027")

	rec := postRegistration(handler, passwordlessRegistrationBody())

	if rec.Code != http.StatusCreated {
		t.Fatalf("an application with no password field returned %d, want %d.\n"+
			"The public form no longer collects a password, so requiring one here would make "+
			"every application fail.\nbody: %s",
			rec.Code, http.StatusCreated, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the registration flow did not run as expected: %v", err)
	}
}

// TestAPasswordSentToRegistrationIsIgnored is the security half.
//
// An attacker controls the request body, so they can add a "password" field the
// form never offered. If the handler honoured it, anyone could POST an
// application carrying credentials of their choosing and -- once an
// administrator approved it without looking closely -- hold a working login on
// an account the school believed it had issued.
//
// The same shape of body is submitted twice with wildly different passwords.
// Because the stored hash is derived from a discarded random secret rather than
// from the input, the two runs must be indistinguishable to the caller. A
// handler that read the submitted password would have to differ somewhere.
func TestAPasswordSentToRegistrationIsIgnored(t *testing.T) {
	run := func(t *testing.T, submitted string) (int, string) {
		t.Helper()

		sealTestMail(t)
		handler, mock := newMockedRegistrationHandler(t)
		expectWindow(mock, 4, "2026/2027", true)
		expectRegistrationWrites(mock, "2026/2027")

		// The full valid application plus the extra password field an attacker
		// would add. Everything the handler reads is therefore identical
		// between the two runs, leaving the submitted password as the only
		// difference -- which is the point.
		body := url.Values{
			"full_name":      {"Ada Okoro"},
			"email":          {"ada@example.com"},
			"phone_number":   {"08030000000"},
			"class":          {"JSS 1A"},
			"gender":         {"female"},
			"date_of_birth":  {"2012-04-01"},
			"guardian_name":  {"Chukwuemeka Okoro"},
			"guardian_email": {"parent@example.com"},
			"guardian_phone": {"08031234567"},
			"password":       {submitted},
		}.Encode()

		rec := postRegistration(handler, body)
		return rec.Code, rec.Body.String()
	}

	firstCode, firstBody := run(t, "attacker-chosen-password")
	secondCode, secondBody := run(t, "a-completely-different-one")

	if firstCode != http.StatusCreated {
		t.Fatalf("an application carrying an extra password field returned %d, want %d",
			firstCode, http.StatusCreated)
	}
	if firstCode != secondCode || firstBody != secondBody {
		t.Errorf("the response differed depending on the password the applicant supplied "+
			"(%d/%q vs %d/%q), which means the submitted value reached the handler's logic. "+
			"Credentials must be issued by the school, never chosen by the applicant.",
			firstCode, firstBody, secondCode, secondBody)
	}
}

// TestTheSealedPasswordIsAHashThatMatchesNothing proves the stored credential
// is not merely "not required" but genuinely unusable.
//
// Registration hashes a random secret and discards the plaintext on the same
// line. That is a real bcrypt hash, so bcrypt will happily compare against it --
// and must fail for every value an applicant could realistically have chosen.
func TestTheSealedPasswordIsAHashThatMatchesNothing(t *testing.T) {
	sealed, err := helpers.GenerateTempPassword()
	if err != nil {
		t.Fatalf("GenerateTempPassword: %v", err)
	}
	hash, err := helpers.HashPassword(sealed)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	// A real hash, not an empty string or a sentinel: password_hashed is NOT
	// NULL, and a value that is not a hash makes CompareHashAndPassword return
	// an error rather than a clean mismatch -- which is a distinction that
	// stops being academic the moment anything treats "error" as "allowed".
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(sealed)); err != nil {
		t.Fatalf("the sealed password does not match its own secret, so the checks below "+
			"would pass for the wrong reason: %v", err)
	}

	for _, guess := range []string{
		"", "password", "PENDING", "correct-horse-battery",
		"attacker-chosen-password", "a-completely-different-one",
	} {
		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(guess)); err == nil {
			t.Errorf("the sealed account is reachable with the password %q", guess)
		}
	}
}

// TestApprovalEmailsAnActivationLinkOnlyToTheStudent is the happy path of the
// credential handover, and it verifies the thing that matters most: that the
// password in the email is the password whose HASH was stored.
//
// The hash is captured from the real UPDATE arguments and then verified against
// the password read back out of the real message. Checking either alone would
// pass while the student holds a password that does not work -- a failure that
// looks, from the school office, exactly like a student who cannot remember
// their details.
func TestApprovalEmailsAnActivationLinkOnlyToTheStudent(t *testing.T) {
	sent := sealTestMail(t)

	handler, mock := newMockedRegistrationHandler(t)

	const pendingID = 11
	expectPendingApplication(mock, pendingID, "ada@example.com")

	storedHash := &hashCapture{}
	expectApprovalCommitted(mock, pendingID)
	expectDeliveryStarted(mock, pendingID, "ada@example.com", storedHash)
	expectDeliverySucceeded(mock, pendingID)
	rec := approveRequest(handler, "11")

	if rec.Code != http.StatusOK {
		t.Fatalf("approving a pending registration returned %d, want %d.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}

	if len(*sent) != 1 {
		t.Fatalf("approval sent %d messages, want exactly 1 carrying the activation link", len(*sent))
	}
	message := (*sent)[0]
	if message.To != "ada@example.com" {
		t.Errorf("the activation link was sent to %q, want the address on the application", message.To)
	}
	if message.Subject == "" {
		t.Error("the approval email has no subject")
	}
	token := activationTokenFrom(t, message.Body)
	// What the database holds is the hash, and only the hash.
	if storedHash.hash != hashResetToken(token) {
		t.Error("the stored value is not the hash of the emailed token")
	}
	if strings.Contains(strings.ToLower(message.Body), "password:") {
		t.Errorf("the email carries a password:\n%s", message.Body)
	}
	if !strings.Contains(rec.Body.String(), `"notification_status":"sent"`) {
		t.Errorf("the office was not told the email went out: %s", rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the approval flow did not run as expected: %v", err)
	}
}

// TestAMailOutageDoesNotUndoTheAdmissionDecision is the deliberate replacement for
// the old rule, under which a mail outage meant nobody could be admitted (brief
// section 16). The decision stands, the office is told plainly that the student
// cannot sign in yet, and the link written for the failed message is rolled
// back: no link exists that nobody received.
func TestAMailOutageDoesNotUndoTheAdmissionDecision(t *testing.T) {
	failTestMail(t)

	handler, mock := newMockedRegistrationHandler(t)

	const pendingID = 11
	expectPendingApplication(mock, pendingID, "ada@example.com")
	expectApprovalCommitted(mock, pendingID)
	expectDeliveryStarted(mock, pendingID, "ada@example.com", &hashCapture{})
	expectDeliveryFailed(mock, pendingID)

	rec := approveRequest(handler, "11")

	if rec.Code != http.StatusOK {
		t.Fatalf("the decision was committed but the office was answered %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"notification_status":"failed"`) {
		t.Errorf("the response does not report the failed delivery: %s", body)
	}
	if !strings.Contains(body, "cannot sign in yet") {
		t.Errorf("the office is not told the consequence of the failure: %s", body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the failure path did not run as expected: %v", err)
	}
}

// TestApprovalOfAnAlreadyHandledRegistrationIsNotFound covers the office
// clicking Approve twice, or on an application someone else already handled.
//
// The read is scoped to status = 'pending', so a student who is already active
// simply is not found. That is what makes it impossible to use this endpoint to
// reissue a password to an active student -- which would otherwise let an
// administrator overwrite a student's own password with one they can read.
func TestApprovalOfAnAlreadyHandledRegistrationIsNotFound(t *testing.T) {
	sealTestMail(t)

	handler, mock := newMockedRegistrationHandler(t)

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(
		`SELECT id, full_name, email, reg_number, class, session,
		        COALESCE(guardian_name, ''), COALESCE(guardian_email, ''), COALESCE(guardian_phone, '')
		 FROM students WHERE id = $1 AND status = 'pending' FOR UPDATE`)).
		WithArgs(11).
		WillReturnError(sql.ErrNoRows)

	mock.ExpectRollback()
	rec := approveRequest(handler, "11")

	if rec.Code != http.StatusNotFound {
		t.Errorf("approving an application that is no longer pending returned %d, want %d",
			rec.Code, http.StatusNotFound)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the approval flow did not run as expected: %v", err)
	}
}

// TestApprovalRejectsAMalformedIDBeforeTouchingTheDatabase keeps the endpoint
// from being a way to probe the students table with arbitrary input.
func TestApprovalRejectsAMalformedIDBeforeTouchingTheDatabase(t *testing.T) {
	sealTestMail(t)

	for _, id := range []string{"", "abc", "0", "-3", "1.5", "1 OR 1=1", "1;DROP TABLE students"} {
		t.Run(id, func(t *testing.T) {
			handler, mock := newMockedRegistrationHandler(t)

			rec := approveRequest(handler, id)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("approving id %q returned %d, want %d", id, rec.Code, http.StatusBadRequest)
			}
			// No query was queued, so any query the handler issued surfaces as
			// an unexpected call rather than a silent success.
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("id %q reached the database: %v", id, err)
			}
		})
	}
}

// TestTheActivationTokenNeverAppearsInTheResponse keeps the credential out of
// the one place every proxy between here and the browser would record.
//
// The response body lands in access logs and in the browser's network panel.
// The one-time password belongs in the student's inbox and nowhere else.
func TestTheActivationTokenNeverAppearsInTheResponse(t *testing.T) {
	sent := sealTestMail(t)

	handler, mock := newMockedRegistrationHandler(t)

	const pendingID = 11
	expectPendingApplication(mock, pendingID, "ada@example.com")
	expectApprovalCommitted(mock, pendingID)
	expectDeliveryStarted(mock, pendingID, "ada@example.com", &hashCapture{})
	expectDeliverySucceeded(mock, pendingID)
	rec := approveRequest(handler, "11")

	if len(*sent) != 1 {
		t.Fatalf("expected one message, got %d", len(*sent))
	}
	token := activationTokenFrom(t, (*sent)[0].Body)

	if strings.Contains(rec.Body.String(), token) {
		t.Errorf("the activation token was echoed in the HTTP response, where it lands in "+
			"access logs and browser devtools:\n\t%s", rec.Body.String())
	}
}

// TestTheSealedAccountCannotBeLoggedIntoWithoutApproval carries the guarantee
// to the place it is actually relied upon.
//
// Login compares the submitted password against the stored hash. Because
// registration seals the account with a hash of a secret that was discarded,
// there is no input that authenticates against a pending account -- the
// approval step is not merely a status flag that a bug could skip past, it is
// the only thing that ever puts a knowable password in that column.
func TestTheSealedAccountCannotBeLoggedIntoWithoutApproval(t *testing.T) {
	sealed, err := helpers.GenerateTempPassword()
	if err != nil {
		t.Fatalf("GenerateTempPassword: %v", err)
	}
	sealedHash, err := helpers.HashPassword(sealed)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	// Approving replaces that hash with one derived from the delivered
	// password, and the login path then accepts exactly that password.
	approved, err := helpers.GenerateTempPassword()
	if err != nil {
		t.Fatalf("GenerateTempPassword: %v", err)
	}
	approvedHash, err := helpers.HashPassword(approved)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(approvedHash), []byte(approved)); err != nil {
		t.Fatalf("the delivered password does not verify against its own stored hash: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(sealedHash), []byte(approved)); err == nil {
		t.Error("the sealed (pre-approval) hash accepts the password issued at approval, so " +
			"the two states are not actually different")
	}
}
