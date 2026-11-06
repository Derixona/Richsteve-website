package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"golang.org/x/crypto/bcrypt"
)

// This file covers how a failed password hash is answered.
//
// bcrypt hashes at most the first 72 bytes of its input, and x/crypto refuses
// anything longer with ErrPasswordTooLong rather than truncating silently. That
// matters because CheckPasswordMatch compares against the same limit at login:
// a password over it can never match afterwards, so storing one would lock the
// account out of the account it was just set on. The limit therefore has to be
// refused at the point it is set, and the refusal has to say what to change.
//
// The failure this replaced was not a leak but a non-answer: four handlers that
// hash a caller-supplied password answered the same failure as 500 "Failed to
// secure your new password", 500 "Failed to hash new password", and 400
// "Password error" -- the last naming neither the field nor the problem.

// tooLongPassword is one byte over what bcrypt accepts.
var tooLongPassword = strings.Repeat("a", 73)

// TestATooLongPasswordIsRefusedAsTheCallersInput checks the branch that is
// reachable from a form: the password is the caller's to fix, so it is a 400
// and the message has to name the limit they exceeded.
func TestATooLongPasswordIsRefusedAsTheCallersInput(t *testing.T) {
	rec := httptest.NewRecorder()

	// The error as helpers.HashPassword actually produces it, wrapping with %w,
	// so this test would fail if that wrapping were dropped.
	writePasswordHashError(rec, fmt.Errorf("password hash failed %w", bcrypt.ErrPasswordTooLong),
		"test")

	if rec.Code != http.StatusBadRequest {
		t.Errorf("a password bcrypt cannot hash was answered %d, want %d: %s",
			rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, "72") {
		t.Errorf("the refusal does not say what the limit is, so the caller has nothing to "+
			"correct: %s", body)
	}
}

// TestAHashFailureIsNotReportedAsTheCallersFault checks the other branch: when
// bcrypt itself fails, the caller did nothing wrong and must not be told they
// did. The detail belongs in the log, not the response.
func TestAHashFailureIsNotReportedAsTheCallersFault(t *testing.T) {
	const detail = "bcrypt: cannot allocate 4096 bytes for the blowfish state"
	rec := httptest.NewRecorder()

	writePasswordHashError(rec, fmt.Errorf("password hash failed %w", errors.New(detail)), "test")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("a failed hash was answered %d, want %d -- the caller cannot act on this",
			rec.Code, http.StatusInternalServerError)
	}
	if body := rec.Body.String(); strings.Contains(body, detail) {
		t.Errorf("the response repeats the internal failure:\n%s", body)
	}
}

// TestActivationRefusesAPasswordBcryptCannotHash drives a real handler, because the
// helper being correct proves nothing about whether the handler calls it. Parent
// registration used to be the path tested here; the office no longer supplies a
// password there, so the place a person now chooses one is what has to refuse it.
//
// No database expectation is queued: an unusable password must be refused before the
// activation token is spent.
func TestActivationRefusesAPasswordBcryptCannotHash(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		db.Close()
	})

	body := fmt.Sprintf(`{"token":"t","new_password":%q}`, tooLongPassword)
	rec := httptest.NewRecorder()
	NewAccountActivationHandler(db).CompleteActivation(rec, httptest.NewRequest(http.MethodPost, "/account/activate", strings.NewReader(body)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("activating with a %d-byte password was answered %d, want %d: %s",
			len(tooLongPassword), rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	if got := rec.Body.String(); !strings.Contains(got, "72") {
		t.Errorf("the refusal does not name the limit: %s", got)
	}
}
