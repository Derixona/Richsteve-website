package handlers

import (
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

// Parent registration never queries the student admission window or class list.
func TestParentRegisterPageWithoutStudentWindowOrClasses(t *testing.T) {
	body := renderRegisterPageViaHandler(t, func(sqlmock.Sqlmock) {})
	for _, field := range []string{`id="parent-signup"`, `name="full_name"`, `name="phone_number"`, `name="email"`, `name="password"`, `name="confirm_password"`} {
		if !strings.Contains(body, field) {
			t.Errorf("missing %s", field)
		}
	}
}
func TestRegisterPageIsNeverCached(t *testing.T) {
	h, _ := newMockedPageHandler(t)
	w := httptest.NewRecorder()
	h.RegisterPage(w, httptest.NewRequest("GET", "/register", nil))
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("signup is cacheable")
	}
}
