package services

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"school-backend/models"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover WHO IS TEXTED, and under what conditions -- the SMS half of
// the two events that can reach a family.
//
// The message bodies are asserted only for the few things that would be a defect
// rather than a wording preference (an amount in the wrong currency, a credential
// in the text). Everything else here is about the decision, because the decision
// is where the money and the disclosure risk live: texting a guardian who did not
// consent, texting the same family twice for one payment, or texting a whole
// class because somebody published results.

// smsArg matches any argument and remembers what it was given, so an assertion
// can be about a value the test cannot know in advance -- a message body
// assembled from a payment, or a dedupe key built from it.
type smsArg struct{ got driver.Value }

func (c *smsArg) Match(v driver.Value) bool {
	c.got = v
	return true
}

// newSMSMockDB returns a mocked database and the mock that drives it, WITHOUT
// the "all expectations were met" cleanup the other helpers in this package
// install.
//
// The omission is deliberate. Several tests here assert that a statement did NOT
// run, and the sqlmock way to say that is to queue an expectation that is left
// unsatisfied -- which the standard cleanup would report as a failure, inverting
// the test. Each test below states its own expectation about the outbox, in
// whichever direction it means.
func newSMSMockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db, mock
}

// enableServiceTestSMS puts the transport into a fully-configured, switched-on
// state for one test, so "SMS is enabled" is something the test states rather
// than something it inherits from whichever machine it runs on.
func enableServiceTestSMS(t *testing.T) {
	t.Helper()
	t.Setenv("SMS_ENABLED", "true")
	t.Setenv("BREVO_SMS_API_KEY", "xkeysib-sms-test-key")
	t.Setenv("BREVO_SMS_SENDER", "Richsteve")
}

// disableSMSEverywhere is the default deployment: no switch, no key, no sender.
func disableSMSEverywhere(t *testing.T) {
	t.Helper()
	t.Setenv("SMS_ENABLED", "")
	t.Setenv("BREVO_SMS_API_KEY", "")
	t.Setenv("BREVO_SMS_SENDER", "")
}

// severMailTransport removes every email transport, so a test that drives a path
// which also sends mail cannot reach a network.
//
// It is not a stub: SendEmail is left in place and allowed to fail the way a
// deployment with no SMTP host fails -- immediately, with a configuration error,
// before any dial. That keeps these tests honest about the thing they are
// checking (a delivery that fails must not undo a committed approval) while
// keeping them offline. godotenv.Load does not overwrite variables that are
// already present in the environment, so setting these to empty here also stops
// a stray .env from reintroducing a transport.
func severMailTransport(t *testing.T) {
	t.Helper()
	t.Setenv("MAIL_PROVIDER", "")
	t.Setenv("BREVO_API_KEY", "")
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("SMTP_USER", "")
	t.Setenv("SMTP_PASSWORD", "")
}

// consentingStudent is receiptTestStudent with the two SMS facts set: a usable
// Nigerian mobile number, and the student's own opt-in.
//
// receiptTestStudent deliberately leaves both unset, because the receipt-routing
// tests are about email. An SMS test that reused it unchanged would be asserting
// that nobody is texted, which is true for the wrong reason.
func consentingStudent() models.Student {
	s := receiptTestStudent()
	s.PhoneNumber = "08030000000"
	s.SMSConsent = true
	return s
}

// expectTheOutboxIsNeverWritten queues the one statement that would record a
// text, and returns a check that it was not reached.
//
// Exactly ONE expectation is queued, and that is what makes the assertion sound.
// ExpectationsWereMet reports whether ALL queued expectations were satisfied, so
// a single queued statement that is left unsatisfied is a precise "this did not
// run"; queueing a second, expected-to-run statement alongside it would make an
// unmet check ambiguous about which of the two was skipped.
//
// The statement chosen is the INSERT rather than the lookup that precedes it,
// because the INSERT is the spend. A deployment that reads a row and then
// discards it has wasted a query; one that writes an outbox row has bought a
// message.
func expectTheOutboxIsNeverWritten(t *testing.T, mock sqlmock.Sqlmock) func() {
	t.Helper()
	mock.ExpectExec(`INSERT INTO sms_outbox`).WillReturnResult(sqlmock.NewResult(1, 1))

	return func() {
		t.Helper()
		if mock.ExpectationsWereMet() == nil {
			t.Error("a text was queued when it must not have been. Either the transport is off, " +
				"or nobody consented, or the publisher did not ask for texts -- and in none of " +
				"those cases may the school be charged for a message.")
		}
	}
}

// TestPaymentApprovalTextsOnlyThePeopleWhoConsented is the consent rule at the
// payment event, the one that can reach a family twice over -- the student and
// every guardian.
//
// The two guardians are deliberately opposite: one consented, one did not. Only
// one of them is texted, and sqlmock would reject a third INSERT as unexpected.
// Consent is not inherited between members of a family, and a phone number being
// on file is not agreement.
func TestPaymentApprovalTextsOnlyThePeopleWhoConsented(t *testing.T) {
	enableServiceTestSMS(t)

	student := consentingStudent()
	payment := receiptTestPayment()

	consentingGuardian := models.Parent{
		ID: 7, FullName: "Chidi Okoro", PhoneNumber: "08031234567", SMSConsent: true,
	}
	silentGuardian := models.Parent{
		ID: 8, FullName: "Ngozi Okoro", PhoneNumber: "08039999999", SMSConsent: false,
	}

	db, mock := newSMSMockDB(t)

	studentKey, studentBody := &smsArg{}, &smsArg{}
	mock.ExpectExec(`INSERT INTO sms_outbox`).
		WithArgs(studentKey, "payment_approved", "+2348030000000", studentBody).
		WillReturnResult(sqlmock.NewResult(1, 1))

	parentKey, parentBody := &smsArg{}, &smsArg{}
	mock.ExpectExec(`INSERT INTO sms_outbox`).
		WithArgs(parentKey, "payment_approved", "+2348031234567", parentBody).
		WillReturnResult(sqlmock.NewResult(1, 1))

	queuePaymentApprovedSMS(db, student, payment, []models.Parent{consentingGuardian, silentGuardian})

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("the payment notification did not text exactly the consented recipients: %v", err)
	}

	if want := "payment_approved:92:student:41"; studentKey.got != want {
		t.Errorf("the student's dedupe key = %v, want %q.\nThe key names the payment AND the "+
			"recipient, which is what lets one payment reach several people while never "+
			"reaching one of them twice.", studentKey.got, want)
	}
	if want := "payment_approved:92:parent:7"; parentKey.got != want {
		t.Errorf("the guardian's dedupe key = %v, want %q", parentKey.got, want)
	}

	studentText, _ := studentBody.got.(string)
	parentText, _ := parentBody.got.(string)

	if !strings.Contains(studentText, "approved") || !strings.Contains(parentText, "approved") {
		t.Errorf("a payment text does not say the payment was approved:\n\t%q\n\t%q", studentText, parentText)
	}
	// A guardian's text names the child it is about. A guardian may have several
	// children at the school, and "your payment" would not say which one.
	if !strings.Contains(parentText, student.FullName) {
		t.Errorf("the guardian's text does not name the child the payment was for: %q", parentText)
	}
}

// TestThePaymentTextNeverCarriesACredentialAndUsesAnASCIIAmount covers the two
// properties of the wording that are defects rather than choices.
//
// NO CREDENTIAL. Nothing about a payment needs one, and a text is readable on a
// lock screen and crosses carriers in the clear.
//
// NO NAIRA SIGN. "₦" is outside the GSM-7 alphabet, so a single one forces the
// whole message into UCS-2 and cuts a segment from 160 characters to 70 -- the
// family receives a longer, joined message and the school pays for the extra
// segment, on every receipt, for the sake of one glyph.
func TestThePaymentTextNeverCarriesACredentialAndUsesAnASCIIAmount(t *testing.T) {
	enableServiceTestSMS(t)

	body := &smsArg{}
	db, mock := newSMSMockDB(t)
	mock.ExpectExec(`INSERT INTO sms_outbox`).WithArgs(&smsArg{}, &smsArg{}, &smsArg{}, body).
		WillReturnResult(sqlmock.NewResult(1, 1))

	queuePaymentApprovedSMS(db, consentingStudent(), receiptTestPayment(), nil)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("no text was queued for a consenting student: %v", err)
	}

	text, _ := body.got.(string)
	if strings.ContainsRune(text, '₦') {
		t.Errorf("the receipt uses the naira sign, which forces every such message into UCS-2 "+
			"and costs a second segment: %q", text)
	}
	if !strings.Contains(text, "NGN") {
		t.Errorf("the receipt does not state the currency in a form every handset renders: %q", text)
	}
	for _, forbidden := range []string{"password", "Password", "OTP", "login", "temppass"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("a payment receipt contains %q. No password, one-time password or other "+
				"credential may be sent by SMS: %q", forbidden, text)
		}
	}
	if runes := len([]rune(text)); runes > 160 {
		t.Errorf("the receipt is %d characters, which is more than one SMS segment: %q", runes, text)
	}
}

// TestPaymentApprovalQueuesNothingWhenSMSIsOff is the default deployment.
//
// Everything else here is in the applicant's favour: the transport is off, but
// the student consented and holds a perfectly usable number. The only reason
// nothing is written is that SMS is switched off, and a deployment that has
// bought no SMS must do no SMS work -- including the email half of this event,
// which is unchanged.
func TestPaymentApprovalQueuesNothingWhenSMSIsOff(t *testing.T) {
	disableSMSEverywhere(t)

	db, mock := newSMSMockDB(t)
	checkNothingRan := expectTheOutboxIsNeverWritten(t, mock)

	queuePaymentApprovedSMS(db, consentingStudent(), receiptTestPayment(), []models.Parent{
		{ID: 7, FullName: "Chidi Okoro", PhoneNumber: "08031234567", SMSConsent: true},
	})

	checkNothingRan()
}

// TestARepeatedApprovalCannotProduceASecondText is the duplicate rule, which
// matters more for SMS than anywhere else in this application.
//
// Brevo documents no idempotency key for this endpoint, so the application has to
// be the thing that refuses to ask twice. The mechanism is the dedupe key, and
// this test asserts the property that makes it work: the key is IDENTICAL for the
// same payment and the same recipient, whatever else changes. A key that varied
// between two runs -- one carrying a timestamp, a retry counter, or the message
// wording -- would let both through, and the family would be told about one
// payment twice.
//
// The second INSERT is made to affect zero rows, which is what ON CONFLICT DO
// NOTHING does on a collision, and is asserted NOT to be an error: a suppressed
// duplicate is the intended outcome, not a failure to report.
func TestARepeatedApprovalCannotProduceASecondText(t *testing.T) {
	enableServiceTestSMS(t)

	student := consentingStudent()
	payment := receiptTestPayment()

	db, mock := newSMSMockDB(t)

	firstKey := &smsArg{}
	mock.ExpectExec(`INSERT INTO sms_outbox`).WithArgs(firstKey, &smsArg{}, &smsArg{}, &smsArg{}).
		WillReturnResult(sqlmock.NewResult(1, 1))
	queuePaymentApprovedSMS(db, student, payment, nil)

	// The same approval, reached a second time.
	secondKey := &smsArg{}
	mock.ExpectExec(`INSERT INTO sms_outbox`).WithArgs(secondKey, &smsArg{}, &smsArg{}, &smsArg{}).
		WillReturnResult(sqlmock.NewResult(0, 0)) // the key already exists; nothing inserted
	queuePaymentApprovedSMS(db, student, payment, nil)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("the second approval did not run as expected: %v", err)
	}
	if firstKey.got != secondKey.got {
		t.Errorf("the dedupe key changed between two notifications for the same payment:\n"+
			"\tfirst:  %v\n\tsecond: %v\n"+
			"A key that varies cannot suppress anything, so two approvals of one payment would "+
			"buy two messages.", firstKey.got, secondKey.got)
	}
}

// TestAPaymentTextIsQueuedWithoutBlockingTheApproval is the ordering rule.
//
// queuePaymentApprovedSMS returns nothing, and must not wait for a delivery, so
// the only failure it could report is a panic or a propagated error. Here the
// outbox write fails outright -- as it would if migration 023 had not been
// applied in this environment -- and the flow must simply carry on. The approval
// is already recorded by the time this runs; a missing courtesy message must
// never be reported to the office as an approval that did not happen.
func TestAPaymentTextIsQueuedWithoutBlockingTheApproval(t *testing.T) {
	enableServiceTestSMS(t)

	db, mock := newSMSMockDB(t)
	mock.ExpectExec(`INSERT INTO sms_outbox`).
		WillReturnError(errors.New(`relation "sms_outbox" does not exist`))

	queuePaymentApprovedSMS(db, consentingStudent(), receiptTestPayment(), nil)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the flow did not reach the outbox write: %v", err)
	}
}

// expectPublicationCore queues the reads NotifyResultPublication makes before
// the SMS half: the class, session and term names, the class roster, and the
// one student's email address.
//
// The email lookup is queued so that the run reaches the point where the flag is
// consulted. SendEmail underneath has no transport in these tests, so it fails
// with a configuration error -- which is the interesting case anyway, because a
// student delivery failing must not stop the SMS decision.
func expectPublicationCore(mock sqlmock.Sqlmock, className string, studentIDs ...int) {
	mock.ExpectQuery(`SELECT name FROM classes WHERE id = \$1`).WithArgs(1).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(className))
	mock.ExpectQuery(`SELECT name FROM academic_sessions WHERE id = \$1`).WithArgs(2).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("2026/2027"))
	mock.ExpectQuery(`SELECT name FROM terms WHERE id = \$1`).WithArgs(3).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("First Term"))

	roster := sqlmock.NewRows([]string{"id"})
	for _, id := range studentIDs {
		roster.AddRow(id)
	}
	mock.ExpectQuery(`SELECT id FROM students WHERE class = \$1 AND status = 'active'`).
		WithArgs(className).WillReturnRows(roster)

	for _, id := range studentIDs {
		mock.ExpectQuery(`SELECT email FROM students WHERE id = \$1`).WithArgs(id).
			WillReturnRows(sqlmock.NewRows([]string{"email"}).AddRow("ada@example.com"))
		mock.ExpectQuery(`SELECT parent_id FROM parent_children`).WithArgs(id).WillReturnRows(sqlmock.NewRows([]string{"parent_id"}))
	}
}

// TestPublishingResultsWithoutAskingTextsNobody is the policy gate, driven
// through the public method so the wiring is covered too.
//
// Publishing is the only event in this application that fans out to a whole
// class, and therefore the only one where a single click can become an unbounded
// bill. So the publisher has to ASK, per publication, and the asking is separate
// from the switch: SMS is enabled here and the student consented, and the class
// is still not texted.
//
// Email behaviour is unchanged and unconditional. It is sent either way.
func TestPublishingResultsWithoutAskingTextsNobody(t *testing.T) {
	enableServiceTestSMS(t)
	severMailTransport(t)

	db, mock := newSMSMockDB(t)
	ns := NewNotificationService(db)

	expectPublicationCore(mock, "JSS 1A", 5)
	checkNothingRan := expectTheOutboxIsNeverWritten(t, mock)

	if err := ns.NotifyResultPublication(1, 2, 3, false); err != nil {
		t.Fatalf("publishing results returned %v, want nil -- a failed email is counted and "+
			"logged, not returned", err)
	}
	checkNothingRan()
}

// TestPublishingResultsTextsTheFamiliesWhenTheProviderAsks is the other half of
// the gate, and it is what makes the test above meaningful rather than vacuous.
//
// The same setup, with the flag true, must produce a text -- otherwise the
// "nobody is texted" result would hold for a reason that has nothing to do with
// the flag. It also pins what the message identifies: the word "published", so
// the recipient knows what happened, and a dedupe key naming the publication,
// so re-running the publication for the same class, session and term cannot text
// the same family again.
func TestPublishingResultsTextsTheFamiliesWhenTheProviderAsks(t *testing.T) {
	enableServiceTestSMS(t)
	severMailTransport(t)

	db, mock := newSMSMockDB(t)
	ns := NewNotificationService(db)

	expectPublicationCore(mock, "JSS 1A", 5)

	expectLinkedParents(mock, 5)
	mock.ExpectQuery(`SELECT full_name, COALESCE\(phone_number, ''\), sms_consent FROM students WHERE id = \$1`).
		WithArgs(5).
		WillReturnRows(sqlmock.NewRows([]string{"full_name", "phone_number", "sms_consent"}).
			AddRow("Ada Okoro", "08030000000", true))

	key, event, recipient, body := &smsArg{}, &smsArg{}, &smsArg{}, &smsArg{}
	mock.ExpectExec(`INSERT INTO sms_outbox`).WithArgs(key, event, recipient, body).
		WillReturnResult(sqlmock.NewResult(1, 1))

	if err := ns.NotifyResultPublication(1, 2, 3, true); err != nil {
		t.Fatalf("publishing results returned %v, want nil", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("the publisher asked for SMS and nothing was queued: %v", err)
	}

	if event.got != "result_published" {
		t.Errorf("event_type = %v, want %q", event.got, "result_published")
	}
	if want := "result_published:JSS 1A:2026/2027:First Term:student:5"; key.got != want {
		t.Errorf("dedupe_key = %v, want %q -- the key names the publication, so running it again "+
			"for the same class cannot text the same family twice", key.got, want)
	}
	if want := "+2348030000000"; recipient.got != want {
		t.Errorf("recipient = %v, want %q -- the local form on file must not be what the outbox "+
			"holds", recipient.got, want)
	}
	message, _ := body.got.(string)
	if !strings.Contains(message, "published") {
		t.Errorf("the result text does not say what happened: %q", message)
	}
	for _, forbidden := range []string{"password", "Password", "OTP"} {
		if strings.Contains(message, forbidden) {
			t.Errorf("the result text contains %q; no credential may be sent by SMS: %q",
				forbidden, message)
		}
	}
}

// TestTheResultPublicationCeilingStopsTheSpendAtAKnownNumber bounds the widest
// fan-out in the application.
//
// The ceiling is what makes the worst case of a mistake -- a mis-clicked box, a
// class rostered wrong -- a known, small amount of money instead of "every family
// on the roll". This walks the accumulator past the limit to check that it
// actually stops rather than only logging.
//
// The class is deliberately larger than the ceiling and every student consented,
// so absent the ceiling every one of them would be texted.
func TestTheResultPublicationCeilingStopsTheSpendAtAKnownNumber(t *testing.T) {
	enableServiceTestSMS(t)

	db, mock := newSMSMockDB(t)
	ns := NewNotificationService(db)

	classSize := maxResultPublicationSMSRecipients + 5
	queued := 0

	for i := 1; i <= classSize; i++ {
		remaining := maxResultPublicationSMSRecipients - queued
		if remaining <= 0 {
			// The real loop still calls the helper; it must issue no statement
			// at all, and no expectation is queued for it, so any statement
			// would be rejected as unexpected.
			if got := ns.queueResultPublicationSMS(i, "JSS 1A", "First Term", "2026/2027", remaining); got != 0 {
				t.Fatalf("the helper queued %d message(s) past the ceiling", got)
			}
			continue
		}

		expectLinkedParents(mock, i)
		mock.ExpectQuery(`SELECT full_name, COALESCE\(phone_number, ''\), sms_consent FROM students WHERE id = \$1`).
			WithArgs(i).
			WillReturnRows(sqlmock.NewRows([]string{"full_name", "phone_number", "sms_consent"}).
				AddRow("Ada Okoro", "08030000000", true))
		mock.ExpectExec(`INSERT INTO sms_outbox`).WillReturnResult(sqlmock.NewResult(1, 1))

		queued += ns.queueResultPublicationSMS(i, "JSS 1A", "First Term", "2026/2027", remaining)
	}

	if queued != maxResultPublicationSMSRecipients {
		t.Errorf("a class of %d consenting students queued %d result text(s), want exactly %d. "+
			"The ceiling is what makes a mis-published class a known cost rather than an "+
			"unbounded bill.", classSize, queued, maxResultPublicationSMSRecipients)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the capped publication did not run as expected: %v", err)
	}
}

// TestTheResultPublicationCeilingIsAppliedBeforeAnythingIsRead holds the cheap
// half of the ceiling.
//
// Reading each remaining student's row and then discarding it would be harmless
// but wrong in a way that is easy to reintroduce, and it would leave the log
// line -- the thing an operator is supposed to notice -- as the only thing
// standing between a full class and a full bill.
func TestTheResultPublicationCeilingIsAppliedBeforeAnythingIsRead(t *testing.T) {
	enableServiceTestSMS(t)

	db, mock := newSMSMockDB(t)
	ns := NewNotificationService(db)

	// No expectations are queued: the helper must issue no statement at all.
	if got := ns.queueResultPublicationSMS(1, "JSS 1A", "First Term", "2026/2027", 0); got != 0 {
		t.Errorf("queueResultPublicationSMS with no budget left queued %d message(s), want 0", got)
	}
	if got := ns.queueResultPublicationSMS(1, "JSS 1A", "First Term", "2026/2027", -3); got != 0 {
		t.Errorf("queueResultPublicationSMS with an exhausted budget queued %d message(s), want 0", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the helper queried the database with no budget left: %v", err)
	}
}
