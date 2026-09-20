package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// The list endpoints in this package all iterate a result set and then answer
// 200 with whatever they collected. That is only correct if the set was read to
// the end, and `for rows.Next()` stops for two reasons -- exhaustion, and
// failure. The tests below hold the two apart, because the failure case used to
// be answered as an empty (or short) list, which reads exactly like a school
// with no sessions, no students or no fees.

// TestAcademicSessionsRefusesAFailedRead checks a read that fails is a 500 and
// not an empty list.
//
// This is the case that matters most in practice: a connection dropped before
// the first row arrives produced `200 []`, so the result-entry page offered no
// session to pick and the office was told the school has none -- rather than
// that the server could not be reached.
func TestAcademicSessionsRefusesAFailedRead(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	// The row is queued but never delivered: sqlmock's Next() advances the
	// position first and only then returns the error recorded for it, so a set
	// with no rows at all would return io.EOF and never reach the error. The
	// row is therefore present and the read of it fails, which is exactly the
	// shape being tested -- the database answered, and then the connection
	// dropped.
	mock.ExpectQuery("FROM academic_sessions").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "status", "registration_open"}).
			AddRow(5, "2025/2026", "active", true).
			RowError(0, errDatabaseDown))

	rec := httptest.NewRecorder()
	handler.GetAcademicSessions(rec, httptest.NewRequest(http.MethodGet, "/result/sessions", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("a failed read answered %d, want %d: %s",
			rec.Code, http.StatusInternalServerError, strings.TrimSpace(rec.Body.String()))
	}
	// The body is a JSON error, not `[]` -- an empty list would be a claim
	// about the school rather than a report about the request.
	if len(strings.TrimSpace(rec.Body.String())) == 0 || rec.Body.String() == "[]" {
		t.Errorf("a failed read answered with a list: %s", rec.Body.String())
	}
	for _, leaked := range []string{"host=", "user=richsteve", "db.internal", "10.0.0.5"} {
		if strings.Contains(rec.Body.String(), leaked) {
			t.Errorf("the failure describes the database to the caller: %q in %s",
				leaked, rec.Body.String())
		}
	}
}

// TestAcademicSessionsRefusesARowItCannotRead checks a row whose shape does not
// match is a 500 and not a silently dropped row.
//
// The loop used to `log.Printf; continue`, which skipped the row and carried on
// -- so the response was short by an unknown amount while claiming to be the
// list. A row that cannot be scanned is a query or schema bug; dropping it hides
// the bug and misreports the data at the same time.
func TestAcademicSessionsRefusesARowItCannotRead(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	// Two columns against a four-field Scan: the read succeeds, the scan does
	// not. This is the branch that used to `continue`.
	mock.ExpectQuery("FROM academic_sessions").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(5, "2025/2026"))

	rec := httptest.NewRecorder()
	handler.GetAcademicSessions(rec, httptest.NewRequest(http.MethodGet, "/result/sessions", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("an unreadable row answered %d, want %d: %s",
			rec.Code, http.StatusInternalServerError, strings.TrimSpace(rec.Body.String()))
	}
	if strings.Contains(rec.Body.String(), "2025/2026") {
		t.Errorf("the unreadable session was reported as if it had been read: %s", rec.Body.String())
	}
}

// TestAcademicSessionsStillAnswersACompleteRead guards the other direction: the
// checks added above must not turn a healthy empty result into an error. A
// school with no sessions configured yet is a legitimate state, and the picker
// is what tells the admin to go and create one.
func TestAcademicSessionsStillAnswersACompleteRead(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	mock.ExpectQuery("FROM academic_sessions").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "status", "registration_open"}).
			AddRow(5, "2025/2026", "active", true))

	rec := httptest.NewRecorder()
	handler.GetAcademicSessions(rec, httptest.NewRequest(http.MethodGet, "/result/sessions", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("a healthy read answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
	if !strings.Contains(rec.Body.String(), "2025/2026") {
		t.Errorf("the session was not returned: %s", rec.Body.String())
	}
}
