package helpers

import (
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// registrationWindowSQL is the lookup RegistrationWindow issues. Written once
// so a change to the query fails every test in this file at the point of the
// change, rather than letting the expectations drift out of step with it.
const registrationWindowSQL = `SELECT id, name, registration_open FROM academic_sessions WHERE status = 'active' ORDER BY id DESC LIMIT 1`

// newMockedAcademicDB returns a *sql.DB backed by sqlmock, with the call to
// ExpectationsWereMet wired into cleanup so a test cannot silently pass by
// leaving an expectation unsatisfied.
func newMockedAcademicDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()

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
	return db, mock
}

// TestRegistrationStateAllowsRegistration pins the single business rule for
// whether a public applicant may create an account.
//
// The rule is a conjunction, and each half matters on its own:
//
//	no session, window open   -- cannot happen, but must not allow
//	session active, window shut -- the ordinary state of a school mid-year
//
// The second case is the entire reason RegistrationState exists. Under the
// implementation this replaced, "session active" WAS "registration open", so
// a school that had finished its intake had no way to say so.
func TestRegistrationStateAllowsRegistration(t *testing.T) {
	cases := []struct {
		name  string
		state RegistrationState
		want  bool
	}{
		{
			name:  "active session with the intake open",
			state: RegistrationState{HasActiveSession: true, Open: true, SessionID: 4, SessionName: "2026/2027"},
			want:  true,
		},
		{
			name:  "active session whose intake has finished",
			state: RegistrationState{HasActiveSession: true, Open: false, SessionID: 4, SessionName: "2026/2027"},
			want:  false,
		},
		{
			name:  "no active session, not even a stale open flag",
			state: RegistrationState{},
			want:  false,
		},
		{
			// Defensive: an open flag with no session is not a state the
			// database can produce, but if it ever were, the answer must still
			// be no -- there is no year to enrol an applicant into.
			name:  "open flag set but no session",
			state: RegistrationState{Open: true},
			want:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.state.AllowsRegistration(); got != tc.want {
				t.Errorf("AllowsRegistration() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRegistrationWindowReadsTheAdminChoice checks that the open/closed flag
// comes from the database rather than being derived from the session's status.
//
// This is the regression test for the conflation itself: both cases below have
// status = 'active', and they must produce different answers.
func TestRegistrationWindowReadsTheAdminChoice(t *testing.T) {
	cases := []struct {
		name string
		open bool
	}{
		{name: "admin has opened the window", open: true},
		{name: "admin has closed the window", open: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockedAcademicDB(t)
			mock.ExpectQuery(regexp.QuoteMeta(registrationWindowSQL)).
				WillReturnRows(sqlmock.NewRows([]string{"id", "name", "registration_open"}).
					AddRow(7, "2026/2027", tc.open))

			state, err := RegistrationWindow(db)
			if err != nil {
				t.Fatalf("RegistrationWindow() returned an error: %v", err)
			}
			if !state.HasActiveSession {
				t.Fatal("HasActiveSession = false for a row that was returned")
			}
			if state.SessionID != 7 || state.SessionName != "2026/2027" {
				t.Errorf("session = (%d, %q), want (7, \"2026/2027\")", state.SessionID, state.SessionName)
			}
			if state.Open != tc.open {
				t.Errorf("Open = %v, want %v", state.Open, tc.open)
			}
			if want := tc.open; state.AllowsRegistration() != want {
				t.Errorf("AllowsRegistration() = %v, want %v", state.AllowsRegistration(), want)
			}
		})
	}
}

// TestRegistrationWindowWithNoActiveSessionIsNotAnError records that a school
// with no session configured is in a valid state rather than a broken one.
//
// Returning sql.ErrNoRows to the caller would make the public registration
// page log a database failure and show a generic "something went wrong" on a
// perfectly ordinary fresh install, and would force every caller to special-
// case the one situation that is guaranteed to happen at least once.
func TestRegistrationWindowWithNoActiveSessionIsNotAnError(t *testing.T) {
	db, mock := newMockedAcademicDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(registrationWindowSQL)).
		WillReturnError(sql.ErrNoRows)

	state, err := RegistrationWindow(db)
	if err != nil {
		t.Fatalf("RegistrationWindow() with no active session returned %v, want nil -- "+
			"no session is a closed window, not a failure", err)
	}
	if state.HasActiveSession {
		t.Error("HasActiveSession = true, but no row was returned")
	}
	if state.AllowsRegistration() {
		t.Error("AllowsRegistration() = true with no active session")
	}
	if state.SessionID != 0 || state.SessionName != "" {
		t.Errorf("session = (%d, %q), want the zero value", state.SessionID, state.SessionName)
	}
}

// TestRegistrationWindowLookupFailureIsReported guards the difference between
// "the school is closed" and "I could not tell".
//
// Collapsing the two would be the dangerous direction: a database outage that
// read as "closed" would silently reject every applicant, and -- worse -- the
// same collapse in the registration handler would read as "open" if the
// sentinel were ever inverted. Callers must be able to tell the two apart, so
// a real failure has to surface as an error.
func TestRegistrationWindowLookupFailureIsReported(t *testing.T) {
	db, mock := newMockedAcademicDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(registrationWindowSQL)).
		WillReturnError(errors.New("connection reset by peer"))

	state, err := RegistrationWindow(db)
	if err == nil {
		t.Fatal("RegistrationWindow() swallowed a database failure; the caller cannot " +
			"distinguish 'registration is closed' from 'I could not find out'")
	}
	if state.AllowsRegistration() {
		t.Error("AllowsRegistration() = true on the error path")
	}
}
