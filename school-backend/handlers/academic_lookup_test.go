package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/helpers"
)

// decodeErrorBody reads the {"error": "..."} shape writeJSONError produces.
func decodeErrorBody(t *testing.T, body string) string {
	t.Helper()
	const prefix = `{"error":"`
	if !strings.HasPrefix(body, prefix) {
		t.Fatalf("body is not a JSON error object: %s", body)
	}
	return strings.TrimSuffix(strings.TrimPrefix(body, prefix), `"}`+"\n")
}

// TestWriteAcademicLookupErrorReportsAConfigurationGapAsTheCallersProblem pins
// the 400 half of the split: the school has not set up an active session, which
// an administrator can fix, so the message says so and reaches the admin intact.
func TestWriteAcademicLookupErrorReportsAConfigurationGapAsTheCallersProblem(t *testing.T) {
	for _, err := range []error{helpers.ErrNoActiveSession, helpers.ErrNoActiveTerm} {
		rec := httptest.NewRecorder()
		writeAcademicLookupError(rec, err, "test")

		if rec.Code != http.StatusBadRequest {
			t.Errorf("%v answered %d, want %d -- a school that has not been set up is "+
				"not a server fault", err, rec.Code, http.StatusBadRequest)
		}
		if got := decodeErrorBody(t, rec.Body.String()); got != err.Error() {
			t.Errorf("body = %q, want the message written for an administrator, %q", got, err.Error())
		}
	}
}

// TestWriteAcademicLookupErrorHidesADatabaseFailure is the regression test for
// the leak this split was introduced to close.
//
// Every one of these call sites used to answer `400 err.Error()`. A pgx
// connection failure names the host, the role and the database, so the body of
// an unauthenticated request was describing the database to whoever asked.
func TestWriteAcademicLookupErrorHidesADatabaseFailure(t *testing.T) {
	rec := httptest.NewRecorder()
	writeAcademicLookupError(rec, helpers.ErrAcademicLookup, "test")

	// A database this server cannot reach is this server's fault, not the
	// caller's, so it must not be answered as a bad request.
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	body := rec.Body.String()
	for _, leaked := range []string{"host=", "user=richsteve", "db.internal", "10.0.0.5", "dial tcp", "pgx"} {
		if strings.Contains(body, leaked) {
			t.Errorf("a failed lookup leaked %q into the response: %s", leaked, body)
		}
	}
}

// TestResultContextErrorSplitsMissingRowFromUnreachableDatabase covers the
// helper both resultContextNames and SetAdminRemark build on.
//
// The distinction is the whole point: a class ID that does not exist is a 400
// the admin can correct, and a database that cannot be read is a 500 they
// cannot. Collapsing them, as these three lookups used to, told the admin their
// input was wrong while the server was broken -- and logged nothing, so the real
// failure left no trace.
func TestResultContextErrorSplitsMissingRowFromUnreachableDatabase(t *testing.T) {
	missing := resultContextError("invalid class", errNoSuchRow)
	if !errors.Is(missing, errNoSuchRow) && missing.Error() != "invalid class" {
		t.Errorf("a missing row = %v, want the specific message the caller can act on", missing)
	}
	if errors.Is(missing, helpers.ErrAcademicLookup) {
		t.Error("a missing row was reported as a failed lookup, so the caller would be " +
			"answered 500 for a class ID it can simply correct")
	}

	unreachable := resultContextError("invalid class", errDatabaseDown)
	if !errors.Is(unreachable, helpers.ErrAcademicLookup) {
		t.Errorf("a database failure = %v, want it tagged helpers.ErrAcademicLookup so the "+
			"caller answers 500 rather than blaming the request", unreachable)
	}
	if strings.Contains(unreachable.Error(), "host=") {
		t.Errorf("a database failure carries driver detail in its message: %v", unreachable)
	}
}

// TestSaveResultsBatchReportsADatabaseOutageAsAnOutage is the end-to-end version
// through a real handler: with the session lookup failing because the database
// is unreachable, the teacher must be told the server could not be reached --
// not that their request was malformed, and not what the driver said.
func TestSaveResultsBatchReportsADatabaseOutageAsAnOutage(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	mock.ExpectQuery("FROM academic_sessions WHERE status").
		WillReturnError(errDatabaseDown)

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("a database outage answered %d, want %d: %s",
			rec.Code, http.StatusInternalServerError, strings.TrimSpace(rec.Body.String()))
	}
	body := rec.Body.String()
	for _, leaked := range []string{"host=", "user=richsteve", "db.internal", "10.0.0.5", "dial tcp"} {
		if strings.Contains(body, leaked) {
			t.Errorf("the response describes the database to the caller: %q in %s", leaked, body)
		}
	}
	// A failed lookup must not have written anything.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a batch refused for an unreachable database still touched it: %v", err)
	}
}
