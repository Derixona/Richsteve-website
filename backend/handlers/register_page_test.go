package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// This file covers what the PUBLIC REGISTRATION PAGE says, and — more
// importantly — what it must never claim.
//
// The bug these tests exist for: the page rendered "Registration Closed" on a
// live deployment whose registration window was genuinely OPEN in PostgreSQL.
// The admin had opened it, the database agreed, and the page told applicants
// the intake was shut. Nothing anywhere told the admin otherwise, so the only
// visible explanation was that their action had not saved.
//
// The cause was a missing precondition — the classes table was empty, so the
// class picker would have had nothing in it — being reported as a decision by
// the school. These tests pin down the three outcomes so the two can never be
// conflated again.

// classesSQL is the lookup the page issues for the class picker. Kept in step
// with helpers.OfficialClasses.
const classesSQL = `SELECT name FROM classes ORDER BY id`

// newMockedPageHandler builds the real PageHandler over a sqlmock database, so
// the page's actual decision logic runs rather than a restatement of it.
func newMockedPageHandler(t *testing.T) (*PageHandler, sqlmock.Sqlmock) {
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
	return &PageHandler{DB: db}, mock
}

// expectClasses queues the class-list lookup.
func expectClasses(mock sqlmock.Sqlmock, names ...string) {
	rows := sqlmock.NewRows([]string{"name"})
	for _, n := range names {
		rows.AddRow(n)
	}
	mock.ExpectQuery(regexp.QuoteMeta(classesSQL)).WillReturnRows(rows)
}

// renderRegisterPage drives the REAL handler against the given expectations
// and returns the rendered page.
//
// t.Chdir moves the test to the repository root first: PageHandler.render
// resolves its template files relative to the working directory, and this
// package's tests otherwise run from handlers/. t.Chdir restores the previous
// directory automatically and fails the test if it is parallel -- which is the
// guard wanted here, since a working-directory change is process-wide.
//
// The order of the queued queries matters: sqlmock matches in order, and the
// handler reads the class list before the window. A reversal would be a real
// change in the handler, so these tests depend on the order deliberately.
func renderRegisterPageViaHandler(t *testing.T, queue func(sqlmock.Sqlmock)) string {
	t.Helper()

	t.Chdir("..")

	handler, mock := newMockedPageHandler(t)
	queue(mock)

	rec := httptest.NewRecorder()
	handler.RegisterPage(rec, httptest.NewRequest(http.MethodGet, "/register", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /register returned %d, want %d.\nbody: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	return rec.Body.String()
}

// TestRegisterPageOffersTheFormWhenTheWindowIsOpenAndAClassExists is the
// baseline the whole flow depends on.
func TestRegisterPageOffersTheFormWhenTheWindowIsOpenAndAClassExists(t *testing.T) {
	body := renderRegisterPageViaHandler(t, func(mock sqlmock.Sqlmock) {
		expectClasses(mock, "Primary 1", "JSS 1")
		expectWindow(mock, 3, "2027/2028", true)
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["RegistrationOpen"] != true {
			t.Error("RegistrationOpen must be true when window is open and classes exist")
		}
		if data["RegistrationUnavailable"] == true {
			t.Error("RegistrationUnavailable must not be true when window is open and classes exist")
		}
		classes, _ := data["Classes"].([]interface{})
		if len(classes) != 2 {
			t.Errorf("expected 2 classes, got %d", len(classes))
		}
		return
	}

	if !strings.Contains(body, `id="full_name"`) {
		t.Error("the application form was not rendered even though the window is open and " +
			"classes exist -- applicants have no way to apply")
	}
	if strings.Contains(body, "Registration Closed") {
		t.Error("the page says registration is closed while the window is open")
	}
	if strings.Contains(body, "Registration Unavailable") {
		t.Error("the page reports an error state even though everything it needs is present")
	}
}

// TestRegisterPageDoesNotClaimClosedWhenNoClassesExist is the bug in one test.
//
// The window is OPEN. The classes table is empty. The page must NOT say the
// school has closed registration, because it has not -- and an admin who reads
// that message concludes, reasonably, that the setting they just changed did
// not save.
func TestRegisterPageDoesNotClaimClosedWhenNoClassesExist(t *testing.T) {
	body := renderRegisterPageViaHandler(t, func(mock sqlmock.Sqlmock) {
		expectClasses(mock) // empty: no rows at all
		expectWindow(mock, 3, "2027/2028", true)
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["RegistrationUnavailable"] != true {
			t.Error("RegistrationUnavailable must be true when no classes exist")
		}
		if data["RegistrationOpen"] == true {
			t.Error("RegistrationOpen must not be true when no classes exist")
		}
		return
	}

	if strings.Contains(body, "Registration Closed") {
		t.Error("the page reports \"Registration Closed\" when the window is OPEN and the real " +
			"problem is that no classes are configured. This is the exact falsehood that sent " +
			"an administrator looking for a setting that had saved correctly.")
	}
	if !strings.Contains(body, "Registration Unavailable") {
		t.Error("the page does not tell the applicant that registration cannot be offered " +
			"right now")
	}
	if strings.Contains(body, `id="full_name"`) {
		t.Error("the form was rendered with an empty class picker, so it cannot be completed")
	}
}

// TestRegisterPageSaysClosedWhenTheWindowIsActuallyClosed keeps the honest
// "closed" case working. Without this, the fix above could be "achieved" by
// never saying closed at all.
func TestRegisterPageSaysClosedWhenTheWindowIsActuallyClosed(t *testing.T) {
	body := renderRegisterPageViaHandler(t, func(mock sqlmock.Sqlmock) {
		expectClasses(mock, "JSS 1")
		expectWindow(mock, 3, "2027/2028", false)
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["RegistrationOpen"] != false {
			t.Error("RegistrationOpen must be false when window is closed")
		}
		return
	}

	if !strings.Contains(body, "Registration Closed") {
		t.Error("a genuinely closed registration window must still say so")
	}
	if !strings.Contains(body, "2027/2028") {
		t.Error("the closed message should name the session whose intake has finished")
	}
	if strings.Contains(body, "Registration Unavailable") {
		t.Error("a deliberate closure must not be reported as an error state")
	}
}

// TestRegisterPageSaysClosedBetweenSessions covers the other genuine closure:
// no active session at all.
func TestRegisterPageSaysClosedBetweenSessions(t *testing.T) {
	body := renderRegisterPageViaHandler(t, func(mock sqlmock.Sqlmock) {
		expectClasses(mock, "JSS 1")
		mock.ExpectQuery(regexp.QuoteMeta(registrationWindowSQL)).WillReturnError(sql.ErrNoRows)
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["RegistrationOpen"] != false {
			t.Error("RegistrationOpen must be false when between sessions")
		}
		return
	}

	if !strings.Contains(body, "Registration Closed") {
		t.Error("with no active session the page must report that registration is not open")
	}
	if !strings.Contains(body, "between academic sessions") {
		t.Error("the message should explain that the school is between sessions, which is worth " +
			"checking back on, rather than implying an intake has closed")
	}
}

// TestRegisterPageReportsAWindowLookupFailureAsUnavailable is the fail-closed
// half: a database error must not be published as "closed".
//
// The form is still withheld -- correct, because the page cannot offer a form
// it cannot verify will be accepted -- but the applicant is told the truth,
// and the operator gets a log line rather than a silent mystery.
func TestRegisterPageReportsAWindowLookupFailureAsUnavailable(t *testing.T) {
	body := renderRegisterPageViaHandler(t, func(mock sqlmock.Sqlmock) {
		expectClasses(mock, "JSS 1")
		mock.ExpectQuery(regexp.QuoteMeta(registrationWindowSQL)).
			WillReturnError(errors.New("connection reset by peer"))
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["RegistrationUnavailable"] != true {
			t.Error("RegistrationUnavailable must be true on database lookup error")
		}
		return
	}

	if strings.Contains(body, "Registration Closed") {
		t.Error("a database failure was reported to the applicant as \"Registration Closed\"")
	}
	if !strings.Contains(body, "Registration Unavailable") {
		t.Error("a database failure should tell the applicant the state could not be checked")
	}
	if !strings.Contains(body, "try again shortly") {
		t.Error("the applicant should be told to retry, which is the only useful advice when " +
			"the state is unknown")
	}
}

// TestRegisterPageReportsAClassLookupFailureAsUnavailable covers the other
// database read. An error here means the class list is UNKNOWN, which is not
// the same as knowing it is empty -- and neither is "closed".
func TestRegisterPageReportsAClassLookupFailureAsUnavailable(t *testing.T) {
	body := renderRegisterPageViaHandler(t, func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery(regexp.QuoteMeta(classesSQL)).
			WillReturnError(errors.New("connection reset by peer"))
		expectWindow(mock, 3, "2027/2028", true)
	})

	if data, ok := parseReactBootstrap(body); ok {
		if data["RegistrationUnavailable"] != true {
			t.Error("RegistrationUnavailable must be true on class lookup error")
		}
		return
	}

	if strings.Contains(body, "Registration Closed") {
		t.Error("a class-list lookup failure was reported as \"Registration Closed\"")
	}
	if !strings.Contains(body, "Registration Unavailable") {
		t.Error("a class-list lookup failure should report that registration is unavailable")
	}
}

// TestRegisterPageIsNeverCached pins the other half of the "I opened
// registration but the page still says it is closed" report.
//
// The page reflects a setting the office can change at any moment. Served with
// no caching directive, a browser is free to reuse a heuristically-cached copy,
// so the page can keep showing a stale answer even after the database agrees it
// is open -- and a plain refresh is not guaranteed to replace it.
func TestRegisterPageIsNeverCached(t *testing.T) {
	t.Chdir("..")

	handler, mock := newMockedPageHandler(t)
	expectClasses(mock, "JSS 1")
	expectWindow(mock, 3, "2027/2028", true)

	rec := httptest.NewRecorder()
	handler.RegisterPage(rec, httptest.NewRequest(http.MethodGet, "/register", nil))

	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("GET /register sent Cache-Control %q, want it to contain \"no-store\". "+
			"Without it the browser may serve a stale copy of a page whose whole "+
			"purpose is to report a value the office can change.", got)
	}
}
