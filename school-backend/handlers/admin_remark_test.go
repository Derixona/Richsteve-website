package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover the admin remark: the office's sentence about a student's
// whole term, added by migration 018.
//
// The property under test throughout is the KEY. A remark belongs to one
// student, one session and one term, and the reason it lives in its own table
// rather than on `results` is that only a (student, session, term) key can stop
// an edit made while looking at one term from landing on another. The batch
// tests in result_batch_test.go are about marks reaching the database; these are
// about a remark reaching the right row and no other.

const (
	remarkStudentID = 101
	remarkSessionID = 5
	remarkTermID    = 2
	// The identity behind ADMIN_STAFF_ID. Its userID is the literal string
	// "admin_staff" while its ROLE is "staff" (see handlers/auth.go), which is
	// what the guard below reads. It is used as the writer here because it is
	// the identity whose userID is not a number, and it is stored verbatim in
	// result_remarks.created_by.
	remarkAdminID = "admin_staff"
)

func newRemarkTestHandler(t *testing.T) (*ResultHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return NewResultHandler(db), mock
}

// remarkCall builds a POST to /result/admin-remark carrying an identity.
func remarkCall(t *testing.T, role, userID string, sessionID, termID int, remark string) *http.Request {
	t.Helper()

	payload, err := json.Marshal(map[string]interface{}{
		"student_id": remarkStudentID,
		"session_id": sessionID,
		"term_id":    termID,
		"remark":     remark,
	})
	if err != nil {
		t.Fatalf("could not serialise the remark: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/result/admin-remark", strings.NewReader(string(payload)))
	req.Header.Set("Content-Type", "application/json")
	if userID == "" {
		return req
	}
	return middleware.WithIdentity(req, userID, role)
}

// expectRemarkExists queues the three existence checks the handler makes before
// writing, in the order it makes them.
//
// They are separate from the foreign keys on purpose: a missing student would
// otherwise surface as a 500 naming a constraint, leaving the caller with no way
// to tell which of the three IDs was wrong.
func expectRemarkExists(mock sqlmock.Sqlmock, studentID, sessionID, termID int) {
	one := func(query string, arg int) {
		mock.ExpectQuery(query).
			WithArgs(arg).
			WillReturnRows(sqlmock.NewRows([]string{"?column?"}).AddRow(1))
	}
	one("SELECT 1 FROM students WHERE id", studentID)
	one("FROM academic_sessions WHERE id", sessionID)
	one("FROM terms WHERE id", termID)
}

type remarkResponse struct {
	Message      string `json:"message"`
	RowsAffected int64  `json:"rows_affected"`
	StudentID    int    `json:"student_id"`
	SessionID    int    `json:"session_id"`
	TermID       int    `json:"term_id"`
	AdminRemark  string `json:"admin_remark"`
}

// TestSetAdminRemarkSavesARemark is the case the feature exists for.
//
// It also pins that the remark is stored TRIMMED. The textarea is a free-text
// field, so a remark typed with a trailing newline would otherwise be stored
// with it and rendered with a ragged gap on every result page that shows it.
func TestSetAdminRemarkSavesARemark(t *testing.T) {
	handler, mock := newRemarkTestHandler(t)

	expectRemarkExists(mock, remarkStudentID, remarkSessionID, remarkTermID)
	mock.ExpectExec("INSERT INTO result_remarks").
		WithArgs(remarkStudentID, remarkSessionID, remarkTermID,
			"A hard-working term. Keep it up.", remarkAdminID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	rec := httptest.NewRecorder()
	handler.SetAdminRemark(rec, remarkCall(t, "staff", remarkAdminID, remarkSessionID, remarkTermID,
		"  A hard-working term. Keep it up.\n  "))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	var body remarkResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("could not decode the response: %v", err)
	}
	if body.AdminRemark != "A hard-working term. Keep it up." {
		t.Errorf("the response echoes %q, which is not what was stored", body.AdminRemark)
	}
	if body.RowsAffected != 1 {
		t.Errorf("rows_affected = %d, want 1; the UI uses this to tell a real write from a no-op", body.RowsAffected)
	}
	if body.StudentID != remarkStudentID || body.SessionID != remarkSessionID || body.TermID != remarkTermID {
		t.Errorf("the response names a different scope than the request: %+v", body)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the remark was not written as expected: %v", err)
	}
}

// remarkUpsertPattern is the statement an edit has to be.
//
// sqlmock collapses whitespace on both the expected and the actual before
// matching, so this asserts the whole statement as one line: the INSERT, the
// conflict target, and the three columns an edit is allowed to touch. That
// matters because a plain INSERT would satisfy every other test in this file
// while quietly accumulating a second row per student and term -- and the read
// path would then have two sentences to choose between with nothing to say
// which was authoritative.
//
// created_by is deliberately absent from the DO UPDATE list: it records who
// first wrote a remark for this student and term, and an edit must not rewrite
// that history.
const remarkUpsertPattern = `INSERT INTO result_remarks .* ON CONFLICT \(student_id, session_id, term_id\) DO UPDATE SET admin_remark = EXCLUDED.admin_remark, updated_by = EXCLUDED.updated_by, updated_at = NOW\(\)`

// TestSetAdminRemarkEditsRatherThanAccumulates checks an edit updates the one
// existing row instead of adding a second.
func TestSetAdminRemarkEditsRatherThanAccumulates(t *testing.T) {
	handler, mock := newRemarkTestHandler(t)

	expectRemarkExists(mock, remarkStudentID, remarkSessionID, remarkTermID)
	// The same statement as a first write; the second one is an UPDATE of the
	// existing row, which is what RowsAffected 0 rows-updated-and-1-inserted
	// looks like from the caller's side.
	mock.ExpectExec(remarkUpsertPattern).
		WithArgs(remarkStudentID, remarkSessionID, remarkTermID, "An improved term.", remarkAdminID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rec := httptest.NewRecorder()
	handler.SetAdminRemark(rec, remarkCall(t, "staff", remarkAdminID, remarkSessionID, remarkTermID, "An improved term."))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the edit did not use the upsert on the remark key: %v", err)
	}
}

// TestSetAdminRemarkKeepsEachTermSeparate is the cross-term test.
//
// One student, the same session, two different terms. The handler is written
// twice with different text, and the term the SQL binds is what distinguishes
// them -- so a remark for First Term cannot be written onto Second Term's row,
// and reading one term can never surface the other's sentence.
func TestSetAdminRemarkKeepsEachTermSeparate(t *testing.T) {
	handler, mock := newRemarkTestHandler(t)

	const secondTermID = remarkTermID + 1

	expectRemarkExists(mock, remarkStudentID, remarkSessionID, remarkTermID)
	mock.ExpectExec("INSERT INTO result_remarks").
		WithArgs(remarkStudentID, remarkSessionID, remarkTermID, "First term.", remarkAdminID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	expectRemarkExists(mock, remarkStudentID, remarkSessionID, secondTermID)
	mock.ExpectExec("INSERT INTO result_remarks").
		WithArgs(remarkStudentID, remarkSessionID, secondTermID, "Second term.", remarkAdminID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	first := httptest.NewRecorder()
	handler.SetAdminRemark(first, remarkCall(t, "admin", remarkAdminID, remarkSessionID, remarkTermID, "First term."))
	if first.Code != http.StatusOK {
		t.Fatalf("the first term's remark failed with %d: %s", first.Code, strings.TrimSpace(first.Body.String()))
	}

	second := httptest.NewRecorder()
	handler.SetAdminRemark(second, remarkCall(t, "admin", remarkAdminID, remarkSessionID, secondTermID, "Second term."))
	if second.Code != http.StatusOK {
		t.Fatalf("the second term's remark failed with %d: %s", second.Code, strings.TrimSpace(second.Body.String()))
	}

	// The two Exec expectations above differ only by term ID and text, so
	// ExpectationsWereMet can only be satisfied if each write bound its own
	// term -- which is what stops the second from overwriting the first.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the two terms' remarks were not written into separate rows: %v", err)
	}
}

// TestSetAdminRemarkAcceptsAnEmptyRemark records that clearing a remark is a
// legitimate edit, not a validation failure.
//
// The ordinary reason is a sentence that should not have been written -- a
// remark left over from a correction, or one entered against the wrong student.
// Refusing to clear it would leave the office with no way to undo its own text.
func TestSetAdminRemarkAcceptsAnEmptyRemark(t *testing.T) {
	handler, mock := newRemarkTestHandler(t)

	expectRemarkExists(mock, remarkStudentID, remarkSessionID, remarkTermID)
	mock.ExpectExec("INSERT INTO result_remarks").
		WithArgs(remarkStudentID, remarkSessionID, remarkTermID, "", remarkAdminID).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rec := httptest.NewRecorder()
	handler.SetAdminRemark(rec, remarkCall(t, "staff", remarkAdminID, remarkSessionID, remarkTermID, "   "))

	if rec.Code != http.StatusOK {
		t.Fatalf("clearing a remark was refused with %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the cleared remark was not written: %v", err)
	}
}

// TestSetAdminRemarkLengthIsCountedInRunes checks the cap measures what the
// admin sees rather than what the database stores.
//
// The column is TEXT, so this limit is not a schema constraint -- it exists so a
// pasted document cannot put an unbounded blob into a field rendered on a
// student's page. Counting bytes would reject a perfectly ordinary remark of
// accented names at half the stated length, so the limit is counted in runes and
// asserted in both directions here.
func TestSetAdminRemarkLengthIsCountedInRunes(t *testing.T) {
	t.Run("a remark of exactly the limit in runes is accepted", func(t *testing.T) {
		handler, mock := newRemarkTestHandler(t)

		// 1000 runes, but 2000 bytes: rejected if the limit counted bytes.
		remark := strings.Repeat("é", maxAdminRemarkLength)

		expectRemarkExists(mock, remarkStudentID, remarkSessionID, remarkTermID)
		mock.ExpectExec("INSERT INTO result_remarks").
			WithArgs(remarkStudentID, remarkSessionID, remarkTermID, remark, remarkAdminID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		rec := httptest.NewRecorder()
		handler.SetAdminRemark(rec, remarkCall(t, "staff", remarkAdminID, remarkSessionID, remarkTermID, remark))

		if rec.Code != http.StatusOK {
			t.Fatalf("a %d-rune remark was refused with %d: %s",
				maxAdminRemarkLength, rec.Code, strings.TrimSpace(rec.Body.String()))
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("the remark was not written as expected: %v", err)
		}
	})

	t.Run("a remark one rune over the limit is refused before anything is read", func(t *testing.T) {
		handler, mock := newRemarkTestHandler(t)

		rec := httptest.NewRecorder()
		handler.SetAdminRemark(rec, remarkCall(t, "staff", remarkAdminID, remarkSessionID, remarkTermID,
			strings.Repeat("a", maxAdminRemarkLength+1)))

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
		}
		// No existence checks are queued, so this passing proves the length is
		// checked before the database is touched at all.
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("an over-long remark reached the database: %v", err)
		}
	})
}

// TestSetAdminRemarkRefusesAScopeThatDoesNotExist covers the three IDs being
// checked individually, so the caller is told which one was wrong rather than
// receiving a foreign-key violation.
func TestSetAdminRemarkRefusesAScopeThatDoesNotExist(t *testing.T) {
	cases := []struct {
		name      string
		exists    []string // queues to set up before the failing one
		failing   string
		wantError string
	}{
		{
			name:      "an unknown student",
			failing:   "SELECT 1 FROM students WHERE id",
			wantError: "Invalid student",
		},
		{
			name:      "an unknown session",
			exists:    []string{"SELECT 1 FROM students WHERE id"},
			failing:   "FROM academic_sessions WHERE id",
			wantError: "Invalid session",
		},
		{
			name:      "an unknown term",
			exists:    []string{"SELECT 1 FROM students WHERE id", "FROM academic_sessions WHERE id"},
			failing:   "FROM terms WHERE id",
			wantError: "Invalid term",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, mock := newRemarkTestHandler(t)

			for _, query := range tc.exists {
				mock.ExpectQuery(query).
					WillReturnRows(sqlmock.NewRows([]string{"?column?"}).AddRow(1))
			}
			mock.ExpectQuery(tc.failing).WillReturnError(errNoSuchRow)

			rec := httptest.NewRecorder()
			handler.SetAdminRemark(rec, remarkCall(t, "admin", remarkAdminID, remarkSessionID, remarkTermID, "Anything."))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
			}
			var body map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("could not decode the response: %v", err)
			}
			if body["error"] != tc.wantError {
				t.Errorf("error = %q, want %q", body["error"], tc.wantError)
			}
			// No Exec is queued, so nothing was written.
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("a refused remark reached the database: %v", err)
			}
		})
	}
}

// TestSetAdminRemarkRejectsAMissingScope checks a request that names no term is
// refused rather than defaulting to one. A default here would be the worst kind
// of quiet bug: a remark written against whatever term happened to be current.
func TestSetAdminRemarkRejectsAMissingScope(t *testing.T) {
	cases := []struct {
		name      string
		sessionID int
		termID    int
	}{
		{"no session", 0, remarkTermID},
		{"no term", remarkSessionID, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, mock := newRemarkTestHandler(t)

			rec := httptest.NewRecorder()
			handler.SetAdminRemark(rec, remarkCall(t, "admin", remarkAdminID, tc.sessionID, tc.termID, "Anything."))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("an unscoped remark reached the database: %v", err)
			}
		})
	}
}

// TestSetAdminRemarkRefusesRolesThatMayNotWrite is the authorization test.
//
// The route in main.go already restricts this endpoint to admin and staff, and
// this repeats the check where the write happens so the rule survives a later
// change to the routing table. Students and parents READ remarks -- and only on
// published results -- so neither may write one, and a teacher may not either.
func TestSetAdminRemarkRefusesRolesThatMayNotWrite(t *testing.T) {
	for _, role := range []string{"student", "parent", "teacher"} {
		t.Run(role, func(t *testing.T) {
			handler, mock := newRemarkTestHandler(t)

			rec := httptest.NewRecorder()
			handler.SetAdminRemark(rec, remarkCall(t, role, "7", remarkSessionID, remarkTermID, "A remark I should not be able to write."))

			if rec.Code != http.StatusForbidden {
				t.Fatalf("a %s was allowed through with %d: %s", role, rec.Code, strings.TrimSpace(rec.Body.String()))
			}
			// Nothing is queued: the refusal must happen before the database is
			// consulted, so a rejected role cannot even probe which students exist.
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("a %s reached the database: %v", role, err)
			}
		})
	}
}

// TestSetAdminRemarkRefusesAnUnauthenticatedCall checks the handler does not
// rely on the route guard alone to know who is writing: created_by and updated_by
// record an identity, and there is none here.
func TestSetAdminRemarkRefusesAnUnauthenticatedCall(t *testing.T) {
	handler, mock := newRemarkTestHandler(t)

	rec := httptest.NewRecorder()
	handler.SetAdminRemark(rec, remarkCall(t, "", "", remarkSessionID, remarkTermID, "Anything."))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an unauthenticated call reached the database: %v", err)
	}
}
