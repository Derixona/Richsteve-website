package handlers

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

// The mark sheet and the save must agree about WHICH SESSION they are talking
// about.
//
// This file guards a defect that was reported as "the teacher enters a score and
// it is not saved". The score WAS saved -- into a session the teacher's page
// never showed, which from the teacher's side is the same thing: they type a
// mark, the page says "Scores saved", they reload the same class and subject,
// and the mark is not there.
//
// THE ASYMMETRY. `results` denormalises session as TEXT, so both paths have to
// turn a session_id into a session NAME before they touch the table:
//
//	READ  -- GetStudentsForClassAndSubject drew the grid from the session_id the
//	         CLIENT sent.
//	WRITE -- effectiveResultSession DISCARDS the client's session_id for a
//	         teacher and substitutes the school's ACTIVE session.
//
// The write-side policy is deliberate, documented and tested
// (TestSaveResultsBatchPinsATeacherToTheActiveSession): a teacher may not choose
// which year they write into. The defect was that the READ did not apply it, so
// the two halves of one save disagreed whenever the teacher's session dropdown
// was not on the active session -- which the page permits, because
// /result/sessions returns every session and the dropdown is enabled for all of
// them.
//
// The fix is that the read now resolves its session through the same
// effectiveResultSession the write uses. The policy itself is unchanged and
// still lives in exactly one place; a teacher is pinned to the active session on
// both sides, and admin/staff keep the explicit value on both sides.
//
// The three tests below pin the read, the write, and the agreement between them,
// so a future change cannot reintroduce the divergence silently.

// The teacher picks this session in the dropdown. It is NOT the school's active
// session; batchSessionID (5, "2026/2027") is, and those constants live in
// result_batch_test.go. Both halves are always driven with this same selection,
// which is what makes the agreement assertion meaningful.
const chosenSessionID = 99

// readContextCall is the request the score-entry grid makes once a teacher has
// chosen a class, subject, session and term.
//
// The class travels as its NAME, because that is what the dropdown holds and
// what the grid query filters on -- the handler resolves the name back to an id
// only to check the assignment. That name is "JSS 1A", so it has to be escaped
// the way a browser escapes it, or the space splits the request line.
func readContextCall(t *testing.T, sessionID int) *http.Request {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet,
		"/result/students-for-class?class="+url.QueryEscape(batchClassName)+
			"&subject_id=10"+
			"&session_id="+itoa(sessionID)+
			"&term_id="+itoa(batchTermID), nil)

	// The caller is the same teacher the write tests use: the numeric id is what
	// the audit column receives, the string is what the handler resolves from.
	return middleware.WithIdentity(req, batchUserID, "teacher")
}

// itoa renders an id the way the query string carries it. The read handler takes
// its ids off the query string, so those expectations match on strings; the
// write handler takes its own off a JSON body and holds them as ints.
func itoa(n int) string {
	return strconv.Itoa(n)
}

// markSheetBody is the JSON the grid returns, narrowed to the fields these tests
// assert on.
type markSheetBody struct {
	Students  []map[string]any `json:"students"`
	Published bool             `json:"published"`
	Class     string           `json:"class"`
	Session   string           `json:"session"`
	Term      string           `json:"term"`
}

// expectMarkSheetQueued queues every query the grid makes for a teacher who
// holds the assignment, in the order the handler issues them.
//
// The session expectations are the point: the active-session lookup appears at
// all, and the name lookup that follows is handed the ACTIVE session's id. A
// handler that went back to trusting the client's session_id would fail on both
// counts.
func expectMarkSheetQueued(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT id FROM classes WHERE name").
		WithArgs(batchClassName).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(batchClassID))

	expectTeacherAuthorized(mock, 10)

	// Resolution through effectiveResultSession: for a teacher this reads the
	// school's active session and ignores the requested id.
	mock.ExpectQuery("FROM academic_sessions WHERE status").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(batchSessionID, batchSessionName))
	mock.ExpectQuery("FROM academic_sessions WHERE id").
		WithArgs(batchSessionID).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(batchSessionName))
	mock.ExpectQuery("FROM terms WHERE id").
		WithArgs(itoa(batchTermID)).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(batchTermName))
	mock.ExpectQuery("FROM subjects WHERE id").
		WithArgs("10").
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Mathematics"))

	// The publication check and the roster carry the ACTIVE session's name, which
	// is what the save will write under.
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM results`).
		WithArgs(batchClassName, batchSessionName, batchTermName).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("FROM students s").
		WithArgs("Mathematics", batchClassName, batchSessionName, batchTermName).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "full_name", "reg_number", "email", "avatar_path",
			"ca_score", "exam_score", "total_score", "grade", "remark",
		}).AddRow(101, "Ada Okoro", "RCC/0001", "ada@example.com", "", 0, 0, 0, "", ""))
}

// TestTheMarkSheetReadsTheActiveSessionLikeTheSaveDoes pins the READ half.
//
// A teacher asks for session 99. The grid must not draw from session 99: it must
// resolve the school's active session, exactly as the save does, so the rows the
// teacher types into are the rows the save will update.
func TestTheMarkSheetReadsTheActiveSessionLikeTheSaveDoes(t *testing.T) {
	handler, mock := newBatchTestHandler(t)
	expectMarkSheetQueued(mock)

	rec := httptest.NewRecorder()
	handler.GetStudentsForClassAndSubject(rec, readContextCall(t, chosenSessionID))

	if rec.Code != http.StatusOK {
		t.Fatalf("the mark sheet was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the mark sheet did not resolve the session the way the save does: %v", err)
	}

	// The response names the session it is really showing, so the page can tell
	// the teacher which year they are editing rather than leaving the dropdown's
	// stale label as the only signal.
	var body markSheetBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("the mark sheet response was not JSON: %v", err)
	}
	if body.Session != batchSessionName {
		t.Errorf("the mark sheet reported session %q, want %q -- the session its marks will "+
			"actually be saved under", body.Session, batchSessionName)
	}
}

// TestTheSaveWritesToTheActiveSessionNotTheOneTheTeacherChose pins the WRITE
// half, which is the deliberate policy the read half now matches.
//
// This is not a new rule; it restates the existing one so the agreement test
// below has two independently-verified halves rather than one assertion that
// could be read either way.
func TestTheSaveWritesToTheActiveSessionNotTheOneTheTeacherChose(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	// The active session, which the handler substitutes for the teacher's choice.
	mock.ExpectQuery("FROM academic_sessions WHERE status").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(batchSessionID, batchSessionName))

	expectTeacherAuthorized(mock, 10)

	// The context lookup resolves the ACTIVE session's name, not the chosen one.
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	mock.ExpectBegin()
	expectSavedRow(mock, 101, "RCC/0001", "Mathematics", 25, 55, 80, "A", "Excellent")
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID,
		batchBodyForSession(t, chosenSessionID,
			scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 25, ExamScore: 55})))

	if rec.Code != http.StatusOK {
		t.Fatalf("the batch was answered %d, want %d: %s",
			rec.Code, http.StatusOK, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the save did not write against the active session: %v", err)
	}
}

// capturedArg matches anything and records what it was given.
//
// It exists so the agreement test can read the session the INSERT actually
// carried, rather than comparing two constants it wrote itself. What is being
// checked is that the two handlers agree, and that is only meaningful if the
// value on each side is observed rather than assumed.
type capturedArg struct{ into *string }

func (c capturedArg) Match(v driver.Value) bool {
	if s, ok := v.(string); ok {
		*c.into = s
	}
	return true
}

// TestTheMarkSheetAndTheSaveAgreeAboutTheSession is the regression guard.
//
// Both handlers are driven with the SAME teacher-facing selection -- the same
// class, subject, term and session_id from the dropdown -- and the session each
// one resolves is observed: the read reports it in its response, and the write
// is caught carrying it in the INSERT. They must be the same session.
//
// Before the fix this test failed with the grid on "2025/2026" and the row
// landing in "2026/2027".
func TestTheMarkSheetAndTheSaveAgreeAboutTheSession(t *testing.T) {
	// What the grid reads.
	readHandler, readMock := newBatchTestHandler(t)
	expectMarkSheetQueued(readMock)

	readRec := httptest.NewRecorder()
	readHandler.GetStudentsForClassAndSubject(readRec, readContextCall(t, chosenSessionID))
	if readRec.Code != http.StatusOK {
		t.Fatalf("the mark sheet was answered %d, want %d: %s",
			readRec.Code, http.StatusOK, strings.TrimSpace(readRec.Body.String()))
	}
	var sheet markSheetBody
	if err := json.Unmarshal(readRec.Body.Bytes(), &sheet); err != nil {
		t.Fatalf("the mark sheet response was not JSON: %v", err)
	}

	// What the save writes, for the same selection.
	writeHandler, writeMock := newBatchTestHandler(t)
	writeMock.ExpectQuery("FROM academic_sessions WHERE status").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(batchSessionID, batchSessionName))
	expectTeacherAuthorized(writeMock, 10)
	expectResultContext(writeMock)
	expectNotPublished(writeMock)
	expectRoster(writeMock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(writeMock, classSubject{10, "Mathematics"})

	// The session argument of the INSERT is captured where the handler passes it.
	// Its position is the tenth placeholder: student_id, student_reg_number,
	// subject, ca, exam, total, grade, remark, term, SESSION, class, actor.
	var writtenSession string
	writeMock.ExpectBegin()
	writeMock.ExpectExec("INSERT INTO results").
		WithArgs(101, "RCC/0001", "Mathematics", 25.0, 55.0, 80.0, "A", "Excellent",
			batchTermName, capturedArg{&writtenSession}, batchClassName, batchAuthorLabel).
		WillReturnResult(sqlmock.NewResult(1, 1))
	writeMock.ExpectCommit()

	writeRec := httptest.NewRecorder()
	writeHandler.SaveResultsBatch(writeRec, batchCall(t, "teacher", batchUserID,
		batchBodyForSession(t, chosenSessionID,
			scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 25, ExamScore: 55})))
	if writeRec.Code != http.StatusOK {
		t.Fatalf("the batch was answered %d, want %d: %s",
			writeRec.Code, http.StatusOK, strings.TrimSpace(writeRec.Body.String()))
	}
	if err := writeMock.ExpectationsWereMet(); err != nil {
		t.Fatalf("the save did not run as expected: %v", err)
	}
	if writtenSession == "" {
		t.Fatal("the INSERT was never observed, so the session it carried cannot be checked")
	}

	// THE ASSERTION. One selection, one session.
	if sheet.Session != writtenSession {
		t.Errorf("THE MARK SHEET AND THE SAVE DISAGREE ABOUT THE SESSION.\n"+
			"  The grid was drawn from session %q.\n"+
			"  The save wrote the mark under session %q.\n\n"+
			"The score would be stored somewhere this page never showed: reloading the same "+
			"class, subject and term would not find it, so from the teacher's side the mark "+
			"was not saved at all -- the page reports success and the value is gone.\n\n"+
			"Both halves must resolve the session through effectiveResultSession "+
			"(handlers/result.go), so that a teacher is pinned to the school's active session "+
			"on the read and on the write.",
			sheet.Session, writtenSession)
	}

	if sheet.Session != batchSessionName {
		t.Errorf("the save and the grid agree, but on %q rather than the school's active "+
			"session %q -- a teacher's write must still be pinned to the active session",
			sheet.Session, batchSessionName)
	}
}
