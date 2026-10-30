package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers the email address itself.
//
// The public form is submitted with novalidate and posted with fetch(), so the
// browser's own type="email" check never runs. That left the endpoint as the
// only thing standing between an applicant and an account whose one-time
// password is emailed to an address no mail server can deliver to -- and it was
// checking only that the field was not empty.
//
// The failure this guards against is quiet and expensive: the school office
// gets a pending application they cannot admit, and the applicant gets an
// account they can never log into, with nothing on screen explaining why.

// registrationBodyWith replaces one field of the standard valid application,
// so each case below differs from a known-good submission in exactly one way.
func registrationBodyWith(field, value string) string {
	values := url.Values{
		"full_name":      {"Ada Okoro"},
		"email":          {"ada@example.com"},
		"phone_number":   {"08030000000"},
		"class":          {"JSS 1A"},
		"gender":         {"female"},
		"date_of_birth":  {"2012-04-01"},
		"guardian_name":  {"Chukwuemeka Okoro"},
		"guardian_email": {"parent@example.com"},
		"guardian_phone": {"08031234567"},
	}
	if value == "" {
		values.Del(field)
	} else {
		values.Set(field, value)
	}
	return values.Encode()
}

// TestMalformedEmailAddressesAreRejected is the defect in one test.
//
// Every value here was accepted before the fix, and each one produces an
// account that can never receive its credentials.
func TestMalformedEmailAddressesAreRejected(t *testing.T) {
	rejected := []struct {
		name  string
		email string
	}{
		{"no @ sign at all", "not-an-email"},
		{"no domain", "ada@"},
		{"no local part", "@example.com"},
		{"no dot in the domain", "ada@example"},
		{"spaces inside the address", "ada okoro@example.com"},
		{"two @ signs", "ada@@example.com"},
		{"a bare word with a dot", "example.com"},
		{"empty", ""},
	}

	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			sealTestMail(t)

			handler, mock := newMockedRegistrationHandler(t)
			expectWindow(mock, 4, "2026/2027", true)
			// Deliberately NO expectations beyond the window check: the email is
			// tested before the class is looked up or the email uniqueness is
			// queried, so an accepted value would show up as an unmatched
			// expectation rather than silently passing.

			rec := postRegistration(handler, registrationBodyWith("email", tc.email))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("an application with the email %q returned %d, want %d.\n"+
					"An account created for this address can never receive its one-time "+
					"password, which exists only in the email (see ApproveStudent).\nbody: %s",
					tc.email, rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}

// TestARejectedEmailCreatesNoAccount is the part that actually matters.
//
// A 400 that still wrote a row would be worse than no check at all: the school
// office would see the application, approve it, and hit a mail failure they
// could not explain, while the applicant's original request had reported an
// error.
func TestARejectedEmailCreatesNoAccount(t *testing.T) {
	sealTestMail(t)

	handler, mock := newMockedRegistrationHandler(t)
	expectWindow(mock, 4, "2026/2027", true)

	rec := postRegistration(handler, registrationBodyWith("email", "not-an-email"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want a 400 for a malformed email, got %d", rec.Code)
	}
	// sqlmock fails on any query the handler ran that was not expected, so
	// reaching this line at all proves no INSERT was attempted.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the handler ran database work it should not have reached: %v", err)
	}
}

// TestAWellFormedEmailIsStillAccepted guards the other direction. A validator
// that rejected real addresses would shut the intake down, which is a far worse
// failure than the one being fixed.
func TestAWellFormedEmailIsStillAccepted(t *testing.T) {
	accepted := []struct {
		name  string
		email string
		want  string
	}{
		{"an ordinary address", "ada@example.com", "ada@example.com"},
		{"a Nigerian school domain", "ada.okoro@school.edu.ng", "ada.okoro@school.edu.ng"},
		{"plus addressing", "ada+e2e@example.com", "ada+e2e@example.com"},
		{"a subdomain", "ada@mail.example.co.uk", "ada@mail.example.co.uk"},
		// A phone's autofill can supply a display name. The address inside it
		// is perfectly valid, so it is unwrapped rather than refused.
		{"a display name around the address", "Ada Okoro <ada@example.com>", "ada@example.com"},
	}

	for _, tc := range accepted {
		t.Run(tc.name, func(t *testing.T) {
			sealTestMail(t)

			handler, mock := newMockedRegistrationHandler(t)
			expectWindow(mock, 4, "2026/2027", true)

			mock.ExpectQuery(`SELECT COUNT\(\*\) FROM classes WHERE name = \$1`).
				WithArgs("JSS 1A").
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			// The uniqueness check and the INSERT must both see the ADDRESS, not
			// the raw field. If the display name were stored, the account would
			// be unreachable in exactly the way this fix exists to prevent.
			mock.ExpectQuery(`SELECT COUNT\(\*\) FROM students WHERE LOWER\(email\) = LOWER\(\$1\)`).
				WithArgs(tc.want).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			// helpers.GenerateRegNumber allocates the lowest free number for the
			// current year now, rather than drawing from student_reg_number_seq.
			mock.ExpectQuery(`FROM generate_series`).
				WithArgs(sqlmock.AnyArg()). // the year pattern
				WillReturnRows(sqlmock.NewRows([]string{"gs"}).AddRow(int64(1)))
			mock.ExpectQuery(`INSERT INTO students`).
				WithArgs(
					"Ada Okoro", "08030000000", tc.want, "JSS 1A", "2026/2027",
					sqlmock.AnyArg(), tc.want, sqlmock.AnyArg(),
					sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
					false,                // sms_consent: this body carries no consent field
					"Chukwuemeka Okoro",  // guardian_name
					"parent@example.com", // guardian_email
					"+2348031234567",     // guardian_phone (normalised)
				).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(11))

			rec := postRegistration(handler, registrationBodyWith("email", tc.email))

			if rec.Code != http.StatusCreated {
				t.Fatalf("a well-formed address %q was rejected with %d, which would block "+
					"real applicants.\nbody: %s", tc.email, rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "valid email") {
				t.Errorf("a valid address %q produced the invalid-email message", tc.email)
			}
		})
	}
}
