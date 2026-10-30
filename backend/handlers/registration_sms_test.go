package handlers

import (
	"database/sql/driver"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers the SMS acknowledgment of a public application: WHO is
// texted, WHAT the message may contain, and what happens when SMS is off, the
// number is unusable, or the outbox write fails.
//
// The rules it exists to hold, in the words of the requirements they come from:
// nothing is texted unless the applicant asked; no message may carry a password
// or any other credential; and none of it may change the registration itself,
// which has already been committed by the time any of this runs.

// capturingArg matches any argument and remembers what it was given, so a test
// can read an INSERT's values without encoding every one of them in WithArgs.
//
// It is used where a value is not known in advance -- a registration number
// allocated from the database, or a message body assembled from it -- and the
// assertion is about what the value is used FOR rather than what it is.
type capturingArg struct{ got driver.Value }

func (c *capturingArg) Match(v driver.Value) bool {
	c.got = v
	return true
}

// newSMSRegistrationHandler builds the real handler over a sqlmock database,
// WITHOUT the usual "all expectations were met" cleanup.
//
// That omission is the point of this file's negative tests. The assertion that
// no outbox row was written is made by queueing an expectation that must NOT be
// satisfied and then checking that it was not -- which the standard helper would
// report as a failure in its own cleanup, inverting the test. Here each test
// states its own expectation about the outbox, in both directions.
func newSMSRegistrationHandler(t *testing.T) (*StudentRegistrationHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewStudentRegistrationHandler(db), mock
}

// expectTheOutboxIsNeverWritten queues an INSERT INTO sms_outbox that the flow
// under test must not perform, and returns a check to run afterwards.
//
// A queued expectation that is never satisfied is what "this statement did not
// run" looks like in sqlmock, and reaching for it in this direction is
// deliberate: asserting the absence of a row by counting rows afterwards would
// need a database, and asserting it by absence of evidence would be satisfied by
// a flow that had not got that far.
func expectTheOutboxIsNeverWritten(t *testing.T, mock sqlmock.Sqlmock) func() {
	t.Helper()
	mock.ExpectExec(`INSERT INTO sms_outbox`).
		WillReturnResult(sqlmock.NewResult(1, 1))

	return func() {
		t.Helper()
		if mock.ExpectationsWereMet() == nil {
			t.Error("an SMS was queued for an applicant who did not consent, or whose number " +
				"could not be used. Nobody may be texted without consent, and nothing may be " +
				"queued that can never be delivered.")
		}
	}
}

// expectRegistrationCore queues the writes every successful application makes,
// and captures the sms_consent value the handler passes to the INSERT.
//
// The consent argument is captured rather than pinned because the point of these
// tests is that the VALUE comes from the form; a test that hard-coded it would
// pass whatever the handler did with the field.
func expectRegistrationCore(mock sqlmock.Sqlmock, consent *capturingArg) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM classes WHERE name = $1`)).
		WithArgs("JSS 1A").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM students WHERE LOWER(email) = LOWER($1)`)).
		WithArgs("ada@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	mock.ExpectQuery(`FROM generate_series`).
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(1)))

	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO students`)).
		WithArgs(
			"Ada Okoro", sqlmock.AnyArg(), "ada@example.com", "JSS 1A", "2026/2027",
			sqlmock.AnyArg(), "ada@example.com", sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			consent,
			"Chukwuemeka Okoro",  // guardian_name
			"parent@example.com", // guardian_email
			"+2348031234567",     // guardian_phone (normalised)
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11))
}

// registrationBodyWithConsent is the standard valid application with the phone
// number and the consent box chosen by the caller, so a case can differ from a
// known-good submission in exactly the two fields that decide whether a text is
// sent. An empty consent string omits the field entirely, which is what a
// browser does with an unticked box.
func registrationBodyWithConsent(phone, consent string) string {
	values := url.Values{
		"full_name":      {"Ada Okoro"},
		"email":          {"ada@example.com"},
		"phone_number":   {phone},
		"password":       {"correct-horse-battery"},
		"class":          {"JSS 1A"},
		"gender":         {"female"},
		"date_of_birth":  {"2012-04-01"},
		"guardian_name":  {"Chukwuemeka Okoro"},
		"guardian_email": {"parent@example.com"},
		"guardian_phone": {"08031234567"},
	}
	if consent != "" {
		values.Set("sms_consent", consent)
	}
	return values.Encode()
}

// enableTestSMS puts the transport into a fully-configured, switched-on state
// for one test, so that "SMS is enabled" is a fact the test states rather than
// one it inherits from the machine it runs on.
func enableTestSMS(t *testing.T) {
	t.Helper()
	t.Setenv("SMS_ENABLED", "true")
	t.Setenv("BREVO_SMS_API_KEY", "xkeysib-sms-test-key")
	t.Setenv("BREVO_SMS_SENDER", "Richsteve")
}

// TestParseSMSConsentOnlyAcceptsAnAffirmative pins the reading of the checkbox.
//
// The direction is what matters. An unticked box is not submitted by a browser
// at all, so "" is the ordinary refusal; and everything not on the truthy list
// is ALSO a refusal. The alternative -- treating an unrecognised value as
// consent -- would let a typo, a stale page or a hand-crafted request buy paid
// messages on somebody's behalf.
func TestParseSMSConsentOnlyAcceptsAnAffirmative(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"true", true},
		{"TRUE", true},
		{"True", true},
		{"  true  ", true},
		{"on", true},
		{"ON", true},
		{"1", true},
		{"yes", true},
		{"Yes", true},

		{"", false},
		{"false", false},
		{"0", false},
		{"off", false},
		{"no", false},
		{"maybe", false},
		{"true=1", false},
		{"tru", false},
		{"'true'", false},
		{"+1", false},
	}

	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			if got := parseSMSConsent(tc.raw); got != tc.want {
				t.Errorf("parseSMSConsent(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

// TestTheFormStoresWhicheverConsentWasSubmitted checks that the value reaching
// the database is the one the applicant chose, in both directions.
//
// Without this, the whole consent mechanism could be wired to a constant and
// every other test in this file would still pass.
func TestTheFormStoresWhicheverConsentWasSubmitted(t *testing.T) {
	cases := []struct {
		name    string
		consent string
		want    bool
	}{
		{"the box was ticked", "true", true},
		{"the box was left alone, so the field is absent", "", false},
		{"the box was explicitly unticked", "false", false},
		{"an unrecognised value", "perhaps", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sealTestMail(t)
			handler, mock := newSMSRegistrationHandler(t)

			expectWindow(mock, 4, "2026/2027", true)
			consent := &capturingArg{}
			expectRegistrationCore(mock, consent)

			// Whatever the consent, an empty phone column means there is no
			// outbox row: this test is about the stored value, and queueing the
			// negative expectation keeps the two concerns from hiding each
			// other.
			checkNoOutbox := expectTheOutboxIsNeverWritten(t, mock)

			rec := postRegistration(handler, registrationBodyWithConsent("", tc.consent))
			if rec.Code != 201 {
				t.Fatalf("registration returned %d, want 201: %s", rec.Code, rec.Body.String())
			}
			checkNoOutbox()

			if got, ok := consent.got.(bool); !ok || got != tc.want {
				t.Errorf("sms_consent written to the database = %v, want %v", consent.got, tc.want)
			}
		})
	}
}

// TestAnApplicantWhoDidNotConsentIsNotTexted is the consent rule itself.
//
// The number here is perfectly valid and the transport is switched on, so the
// ONLY reason no message is queued is that nobody agreed to it. Being reachable
// is not the same as having agreed, and this test is what keeps the two apart.
func TestAnApplicantWhoDidNotConsentIsNotTexted(t *testing.T) {
	enableTestSMS(t)
	sealTestMail(t)
	handler, mock := newSMSRegistrationHandler(t)

	expectWindow(mock, 4, "2026/2027", true)
	expectRegistrationCore(mock, &capturingArg{})
	checkNoOutbox := expectTheOutboxIsNeverWritten(t, mock)

	// A real, deliverable Nigerian mobile number, and no consent field.
	rec := postRegistration(handler, registrationBodyWithConsent("08030000000", ""))
	if rec.Code != 201 {
		t.Fatalf("registration returned %d, want 201: %s", rec.Code, rec.Body.String())
	}
	checkNoOutbox()
}

// TestAnUnusableNumberIsSkippedQuietlyAndDoesNotFailTheRegistration covers the
// ordinary case of a phone column holding something the school cannot dial.
//
// The registration must still succeed. Refusing an application because a text
// could not be queued would lose the school an applicant over a courtesy
// message, and an applicant whose number was mistyped would see a failure with
// nothing on screen explaining which field caused it.
func TestAnUnusableNumberIsSkippedQuietlyAndDoesNotFailTheRegistration(t *testing.T) {
	cases := []struct {
		name  string
		phone string
	}{
		{"empty", ""},
		{"not a number", "not a number"},
		{"ambiguous subscriber-only form", "8030000000"},
		{"too short", "080300000"},
		{"a landline", "01234567890"},
		{"letters mixed in", "0803ABC0000"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			enableTestSMS(t)
			sealTestMail(t)
			handler, mock := newSMSRegistrationHandler(t)

			expectWindow(mock, 4, "2026/2027", true)
			expectRegistrationCore(mock, &capturingArg{})
			checkNoOutbox := expectTheOutboxIsNeverWritten(t, mock)

			rec := postRegistration(handler, registrationBodyWithConsent(tc.phone, "true"))
			if rec.Code != 201 {
				t.Fatalf("registration with phone %q returned %d, want 201: %s",
					tc.phone, rec.Code, rec.Body.String())
			}
			checkNoOutbox()
		})
	}
}

// TestAConsentingApplicantGetsOneCredentialFreeAcknowledgement is the positive
// case, and it asserts both what the message must contain and what it must not.
//
// MUST: enough for the applicant to recognise it as theirs -- the school's name,
// their own name, and the registration number they were just given.
//
// MUST NOT: any credential. The applicant does not have one at this point; the
// one-time password that lets them log in does not exist until the office
// approves the application (see ApproveStudent), and it must never be sent by
// text even then. A text message is readable on a lock screen and crosses
// networks and carriers in the clear, so this test also checks that the
// password submitted with the form does not ride along.
func TestAConsentingApplicantGetsOneCredentialFreeAcknowledgement(t *testing.T) {
	enableTestSMS(t)
	sealTestMail(t)
	handler, mock := newSMSRegistrationHandler(t)

	expectWindow(mock, 4, "2026/2027", true)
	expectRegistrationCore(mock, &capturingArg{})

	key, event, recipient, body := &capturingArg{}, &capturingArg{}, &capturingArg{}, &capturingArg{}
	mock.ExpectExec(`INSERT INTO sms_outbox`).
		WithArgs(key, event, recipient, body).
		WillReturnResult(sqlmock.NewResult(1, 1))

	rec := postRegistration(handler, registrationBodyWithConsent("08030000000", "true"))
	if rec.Code != 201 {
		t.Fatalf("registration returned %d, want 201: %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("no SMS was queued for a consenting applicant whose registration succeeded: %v", err)
	}

	if event.got != "registration_received" {
		t.Errorf("event_type = %v, want %q", event.got, "registration_received")
	}
	if want := "registration_received:student:11"; key.got != want {
		t.Errorf("dedupe_key = %v, want %q -- the key is what stops a retried request from "+
			"producing a second text", key.got, want)
	}
	if want := "+2348030000000"; recipient.got != want {
		t.Errorf("recipient = %v, want %q -- the local form the applicant typed must not be "+
			"what the outbox holds", recipient.got, want)
	}

	message, _ := body.got.(string)
	for _, want := range []string{"Richsteve Academy", "Ada Okoro", "received your application"} {
		if !strings.Contains(message, want) {
			t.Errorf("the acknowledgment does not contain %q, so the applicant cannot tell what "+
				"the message is about:\n\t%s", want, message)
		}
	}
	for _, forbidden := range []string{"correct-horse-battery", "password", "Password", "OTP"} {
		if strings.Contains(message, forbidden) {
			t.Errorf("the acknowledgment contains %q. No password, one-time password or other "+
				"credential may be sent by SMS:\n\t%s", forbidden, message)
		}
	}
}

// TestRegistrationIsUnaffectedWhenSMSIsOff is the "no failing existing
// workflows" requirement in one test.
//
// SMS is off by default, and a deployment that has not bought any must behave
// exactly as it did before the feature existed: the application succeeds, no row
// is written, and nothing is logged as a failure.
func TestRegistrationIsUnaffectedWhenSMSIsOff(t *testing.T) {
	t.Setenv("SMS_ENABLED", "")
	t.Setenv("BREVO_SMS_API_KEY", "")
	t.Setenv("BREVO_SMS_SENDER", "")

	sealTestMail(t)
	handler, mock := newSMSRegistrationHandler(t)

	expectWindow(mock, 4, "2026/2027", true)
	expectRegistrationCore(mock, &capturingArg{})
	checkNoOutbox := expectTheOutboxIsNeverWritten(t, mock)

	// Consent given and a perfect number: the ONLY reason nothing is queued is
	// that the transport is off.
	rec := postRegistration(handler, registrationBodyWithConsent("08030000000", "true"))
	if rec.Code != 201 {
		t.Fatalf("registration returned %d with SMS off, want 201: %s", rec.Code, rec.Body.String())
	}
	checkNoOutbox()
}

// TestARegistrationSurvivesAnOutboxWriteFailure pins the ordering rule: the
// notification is a courtesy, and the application is already committed.
//
// The applicant must still be told their application was received. Telling them
// it failed because a queue table was unavailable would be false in the one
// direction they would act on -- by applying again, creating a duplicate.
func TestARegistrationSurvivesAnOutboxWriteFailure(t *testing.T) {
	enableTestSMS(t)
	sealTestMail(t)
	handler, mock := newSMSRegistrationHandler(t)

	expectWindow(mock, 4, "2026/2027", true)
	expectRegistrationCore(mock, &capturingArg{})

	// The outbox write fails, as it would if the migration had not been applied.
	mock.ExpectExec(`INSERT INTO sms_outbox`).
		WillReturnError(errors.New(`relation "sms_outbox" does not exist`))

	rec := postRegistration(handler, registrationBodyWithConsent("08030000000", "true"))
	if rec.Code != 201 {
		t.Fatalf("registration returned %d when the outbox write failed, want 201. The "+
			"application is already committed and a failed text must not report it as "+
			"failed: %s", rec.Code, rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the registration flow did not run as expected: %v", err)
	}
}

// TestTheRegistrationEnqueueIsScopedToTheApplicant holds the scope boundary.
//
// A newly registered student has no parent linked to them yet -- the parent
// links to the child, and that happens later -- so there is no guardian to
// notify and no lookup that could find one. The two structural facts this test
// guards are the dedupe key (which names the student row, so a retried request
// cannot produce a second text) and the quiet handling of an unusable recipient
// (which is what keeps every applicant without a usable phone number from
// producing a warning).
func TestTheRegistrationEnqueueIsScopedToTheApplicant(t *testing.T) {
	source, err := os.ReadFile("registration.go")
	if err != nil {
		t.Fatalf("read registration.go: %v", err)
	}
	text := string(source)

	if !strings.Contains(text, "registration_received:student:%d") {
		t.Error("the registration dedupe key no longer names the student row; a key that varied " +
			"between two submissions of the same application would let both through")
	}
	if !strings.Contains(text, "errors.Is(err, sms.ErrUnusableRecipient)") {
		t.Error("the registration enqueue no longer treats an unusable recipient as an ordinary " +
			"skip, so every applicant without a usable phone number would produce a warning")
	}
	if !strings.Contains(text, "if !consented {") {
		t.Error("the registration enqueue no longer refuses outright when consent is absent; " +
			"consent must be checked before anything else, not left to the outbox")
	}
}
