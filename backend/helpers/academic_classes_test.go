package helpers

import (
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers the two class-list lookups, and it exists because of a
// specific live failure.
//
// An admin opened student registration, the database agreed
// (academic_sessions.registration_open = TRUE), and the public page still
// refused to show the application form. The link that broke was here: the
// `classes` table was EMPTY, so the form's class picker would have had no
// options and the page correctly withheld a form that could not be completed.
//
// Which means the whole public registration flow rests on one distinction that
// nothing was testing:
//
//	the class list is EMPTY   -- a real, reportable state: the school has no
//	                             classes configured, and helpers.OfficialClasses
//	                             must say so with a nil error so the caller can
//	                             tell it apart from a fault
//	the lookup FAILED         -- a database fault, which must surface as an
//	                             error so no caller can mistake it for "no
//	                             classes" and, worse, for "nothing to validate
//	                             against"
//
// Collapsing those two is not cosmetic. RegistrationHandler.PublicRegisterStudent
// validates the submitted class through IsOfficialClass, so if a failure read as
// an empty list rather than an error, every application would be refused with
// "Please choose one of the school's classes" -- the school's own fault reported
// as the applicant's mistake, with nothing in the logs to say otherwise.

// classesListSQL is the class-list lookup. Written once so a change to the query
// fails here at the point of the change.
const classesListSQL = `SELECT name FROM classes ORDER BY id`

// isOfficialClassSQL is the single-class lookup used to validate a submission.
const isOfficialClassSQL = `SELECT COUNT(*) FROM classes WHERE name = $1`

// TestOfficialClassesReturnsAnEmptyListForAnEmptyTable is the distinction the
// public registration page depends on.
//
// An empty table is NOT an error. It is the state that took public registration
// down on a live deployment, and the page has to be able to report it as what
// it is -- "the class list is empty" -- rather than as "the database could not
// be read", which is what an error here would mean.
func TestOfficialClassesReturnsAnEmptyListForAnEmptyTable(t *testing.T) {
	db, mock := newMockedAcademicDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(classesListSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"name"})) // no rows at all

	names, err := OfficialClasses(db)
	if err != nil {
		t.Fatalf("OfficialClasses() on an empty table returned %v, want nil -- an empty "+
			"class list is a state to report, not a failure to log", err)
	}
	if len(names) != 0 {
		t.Errorf("OfficialClasses() = %v, want an empty list", names)
	}
	if names == nil {
		t.Error("OfficialClasses() returned a nil slice for an empty table; callers and " +
			"templates handle an empty list, but a nil one is a different thing to reason " +
			"about and discourages the check that matters")
	}
}

// TestOfficialClassesReportsALookupFailureAsAnError is the fail-closed half.
//
// A database fault must never be readable as "the school has no classes",
// because the two lead to opposite conclusions: an empty list is reported to
// the applicant as an unavailable form, while a failure is a fault the operator
// has to see in the logs.
func TestOfficialClassesReportsALookupFailureAsAnError(t *testing.T) {
	db, mock := newMockedAcademicDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(classesListSQL)).
		WillReturnError(errors.New("connection reset by peer"))

	names, err := OfficialClasses(db)
	if err == nil {
		t.Fatal("OfficialClasses() swallowed a database failure; a caller cannot then tell " +
			"'no classes are configured' from 'the classes could not be read', and the two " +
			"need different answers")
	}
	if names != nil {
		t.Errorf("OfficialClasses() returned %v alongside an error, want no list at all", names)
	}
}

// TestOfficialClassesReturnsTheConfiguredNamesInOrder pins the list itself.
//
// The order is the school's configured order (classes.id), which is the order
// the public form's class picker renders. The names are load-bearing strings:
// students.class stores the name as free text and IsOfficialClass matches it
// exactly, so a name that drifts here silently stops matching the class list
// that registrations are validated against.
func TestOfficialClassesReturnsTheConfiguredNamesInOrder(t *testing.T) {
	db, mock := newMockedAcademicDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(classesListSQL)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).
			AddRow("Primary 1").
			AddRow("Primary 2").
			AddRow("JSS 1"))

	names, err := OfficialClasses(db)
	if err != nil {
		t.Fatalf("OfficialClasses() returned an error: %v", err)
	}
	want := []string{"Primary 1", "Primary 2", "JSS 1"}
	if len(names) != len(want) {
		t.Fatalf("OfficialClasses() = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Errorf("OfficialClasses()[%d] = %q, want %q -- the picker's order and the "+
				"stored class names must not drift", i, names[i], want[i])
		}
	}
}

// TestIsOfficialClassAcceptsOnlyConfiguredClasses pins the server-side check
// that stops an applicant registering into an arbitrary, freely-typed class.
//
// The public form submits the class as ordinary form data, so this is the only
// thing standing between the classes table and whatever a caller decides to
// type into it.
func TestIsOfficialClassAcceptsOnlyConfiguredClasses(t *testing.T) {
	cases := []struct {
		name   string
		count  int
		wantOK bool
		why    string
	}{
		{
			name:   "a class the school has configured",
			count:  1,
			wantOK: true,
			why:    "a real class must be accepted or nobody can register",
		},
		{
			name:   "a class that does not exist",
			count:  0,
			wantOK: false,
			why:    "an unrecognised class must be refused, not stored as free text",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newMockedAcademicDB(t)
			mock.ExpectQuery(regexp.QuoteMeta(isOfficialClassSQL)).
				WithArgs(tc.name).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.count))

			ok, err := IsOfficialClass(db, tc.name)
			if err != nil {
				t.Fatalf("IsOfficialClass(%q) returned an error: %v", tc.name, err)
			}
			if ok != tc.wantOK {
				t.Errorf("IsOfficialClass(%q) = %v, want %v: %s", tc.name, ok, tc.wantOK, tc.why)
			}
		})
	}
}

// TestIsOfficialClassReportsALookupFailureAsAnError keeps a validation fault
// from being read as a refusal.
//
// The handler answers 500 for an error and 400 for a false, and the difference
// reaches a real applicant: one says the school's system is broken, the other
// says they chose a class that does not exist -- while they are looking at a
// picker the school itself populated.
func TestIsOfficialClassReportsALookupFailureAsAnError(t *testing.T) {
	db, mock := newMockedAcademicDB(t)
	mock.ExpectQuery(regexp.QuoteMeta(isOfficialClassSQL)).
		WithArgs("JSS 1").
		WillReturnError(errors.New("connection reset by peer"))

	ok, err := IsOfficialClass(db, "JSS 1")
	if err == nil {
		t.Fatal("IsOfficialClass() swallowed a database failure. The handler would then " +
			"refuse a perfectly valid class with 'Please choose one of the school's classes' " +
			"and nothing would say the lookup had failed")
	}
	if ok {
		t.Error("IsOfficialClass() reported true alongside an error")
	}
}
