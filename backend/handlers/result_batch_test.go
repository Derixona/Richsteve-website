package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"school-backend/middleware"

	"github.com/DATA-DOG/go-sqlmock"
)

// These tests cover batch score saving: the path that lets a teacher enter a
// whole class's marks and have all of them reach the database, or none of them.
//
// The failure being fixed was invisible. The grid accepted marks in every cell
// and only an individual save ever wrote anything, so typing a class's scores
// and then refreshing the page discarded the lot without an error. Every case
// below is therefore about the same question: after this call returns, is what
// the caller was told the truth about what is in the database?

// The errors the mocked lookups return.
//
// WHY errNoSuchRow IS sql.ErrNoRows AND NOT errors.New("sql: no rows in result
// set"). It used to be the latter: a fresh error that merely spelled the same
// message. The production code asked `err == sql.ErrNoRows`, which was false for
// it, so every test here that meant to exercise "the row is not there" actually
// exercised the branch for "the lookup blew up" -- and passed, because at the
// time both branches answered 400. The moment they were told apart, those tests
// failed, which is how the mistake surfaced. A double that imitates a sentinel
// by its text is not a double for that sentinel.
//
// errDatabaseDown is the other case, and is deliberately NOT a row-level error:
// its text carries the kind of detail a real driver failure does (a host, a
// user), so the tests that use it are testing that none of it reaches a client.
var (
	errNoActiveSession = sql.ErrNoRows
	errNoSuchRow       = sql.ErrNoRows
	errDatabaseDown    = errors.New("dial tcp 10.0.0.5:5432: connect: connection refused (host=db.internal user=richsteve)")
)

const (
	batchClassID     = 3
	batchSessionID   = 5
	batchTermID      = 2
	batchClassName   = "JSS 1A"
	batchSessionName = "2026/2027"
	batchTermName    = "First Term"
	// batchTeacherID is the teachers.id the authenticated caller resolves to, and
	// batchUserID is the same number as the context user ID string that
	// middleware.AuthMiddleWare stores. Writing a score is a teacher-only
	// operation, so the caller in these tests is a teacher.
	batchTeacherID = 9
	batchUserID    = "9"
	// batchAuthorLabel is what actually lands in results.entered_by /
	// results.updated_by: the same teacher, as TEXT.
	//
	// Those columns are VARCHAR(100) (migrations 019 and 004) holding the numeric
	// teachers.id, so the id must be rendered as a string before it reaches the
	// driver. It is a separate constant from batchTeacherID on purpose -- the
	// distinction is the whole point. Passing the int made pgx, which describes
	// the statement and learns the parameter is varchar, fail with "cannot find
	// encode plan" and roll back every save. Keeping the expected value typed as a
	// string is what makes these expectations catch a regression to the int,
	// whereas a permissive mock would have accepted either.
	batchAuthorLabel = "9"
)

// newBatchTestHandler wires a ResultHandler to a mocked database.
//
// NewResultHandler is used rather than a struct literal so the test exercises
// the same construction main.go uses; its two service constructors only store
// the *sql.DB, so nothing here reaches the database before the handler does.
func newBatchTestHandler(t *testing.T) (*ResultHandler, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("could not create the mock database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	return NewResultHandler(db), mock
}

// rosterStudent and classSubject are the rows the two lookups return. They are
// separate types because they mean different things: the roster carries the
// registration number denormalised onto each result row, the subject list
// carries the name a score is filed under.
type rosterStudent struct {
	id  int
	reg string
}

type classSubject struct {
	id   int
	name string
}

// expectResultContext queues the three name lookups the handler makes before it
// touches the results table.
//
// The `results` table stores class, session and term as TEXT rather than IDs, so
// these three queries are what turn the request's IDs into the strings that are
// actually written -- which is also why a request naming a class that does not
// exist is refused here rather than half-written later.
func expectResultContext(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT name FROM classes WHERE id").
		WithArgs(batchClassID).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(batchClassName))
	mock.ExpectQuery("FROM academic_sessions WHERE id").
		WithArgs(batchSessionID).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(batchSessionName))
	mock.ExpectQuery("FROM terms WHERE id").
		WithArgs(batchTermID).
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow(batchTermName))
}

func expectRoster(mock sqlmock.Sqlmock, students ...rosterStudent) {
	rows := sqlmock.NewRows([]string{"id", "reg_number"})
	for _, student := range students {
		rows.AddRow(student.id, student.reg)
	}
	mock.ExpectQuery("SELECT id, reg_number FROM students WHERE class").
		WithArgs(batchClassName).
		WillReturnRows(rows)
}

func expectClassSubjects(mock sqlmock.Sqlmock, subjects ...classSubject) {
	rows := sqlmock.NewRows([]string{"id", "name"})
	for _, subject := range subjects {
		rows.AddRow(subject.id, subject.name)
	}
	mock.ExpectQuery("FROM class_subjects cs").
		WithArgs(batchClassID).
		WillReturnRows(rows)
}

// expectActiveSession queues the lookup that pins a teacher's write to the
// school's active academic session.
//
// This runs before anything else in the handler because a teacher may not choose
// which year they are writing into -- whatever session_id the request claims is
// discarded and replaced by this row. Only teacher callers reach it, which is
// why the tests below that use an admin or staff identity do not queue it.
func expectActiveSession(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("FROM academic_sessions WHERE status").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(batchSessionID, batchSessionName))
}

// expectTeacherAuthorized queues the two lookups authorizeScoreWrite makes for
// each distinct subject in the batch: the caller must resolve to a real teachers
// row with role = 'teacher', and must hold an assignment for that exact
// (class, subject) pair. A teacher may be assigned several subjects; pass each
// of the batch's subject IDs and each is queued here.
//
// Both are EXISTS queries against the same tables the handler reads, so these
// expectations are also the record of what the authorization rule actually
// consults -- if the rule ever stopped checking teacher_assignments, the call
// count here would change and the test would say so.
func expectTeacherAuthorized(mock sqlmock.Sqlmock, subjectIDs ...int) {
	mock.ExpectQuery("FROM teachers WHERE id").
		WithArgs(batchTeacherID).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	for _, subjectID := range subjectIDs {
		mock.ExpectQuery("FROM teacher_assignments").
			WithArgs(batchTeacherID, batchClassID, subjectID).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	}
}

// expectNotPublished queues the publication check every write path makes before
// it opens a transaction. Published results are read-only, so a batch against a
// published class must be refused even when everything else about it is valid.
func expectNotPublished(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM results`).
		WithArgs(batchClassName, batchSessionName, batchTermName).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

// batchCall builds a POST to /result/save-batch carrying an identity.
//
// middleware.WithIdentity is the test seam for the context keys AuthMiddleWare
// sets; the handler reads the caller the same way it does on a real request.
// Passing an empty userID leaves the request unauthenticated.
func batchCall(t *testing.T, role, userID, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/result/save-batch", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if userID == "" {
		return req
	}
	return middleware.WithIdentity(req, userID, role)
}

// batchBody serialises a sheet exactly as the browser would send it.
func batchBody(t *testing.T, entries ...scoreEntry) string {
	t.Helper()
	return batchBodyForSession(t, batchSessionID, entries...)
}

func batchBodyForSession(t *testing.T, sessionID int, entries ...scoreEntry) string {
	t.Helper()

	payload := batchSaveRequest{
		ClassID:   batchClassID,
		SessionID: sessionID,
		TermID:    batchTermID,
		Entries:   entries,
	}
	if payload.Entries == nil {
		// A variadic call with no entries leaves the slice nil, which marshals
		// to `null` rather than `[]`. The handler treats both as empty, but the
		// test should send what the frontend sends.
		payload.Entries = []scoreEntry{}
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("could not serialise the batch: %v", err)
	}
	return string(encoded)
}

// saveRow is one queued write: the arguments the handler is expected to bind
// for a single entry, in the order the INSERT binds them.
func expectSavedRow(mock sqlmock.Sqlmock, studentID int, regNumber, subjectName string, ca, exam, total float64, grade, remark string) {
	mock.ExpectExec("INSERT INTO results").
		WithArgs(studentID, regNumber, subjectName, ca, exam, total, grade, remark,
			batchTermName, batchSessionName, batchClassName, batchAuthorLabel).
		WillReturnResult(sqlmock.NewResult(1, 1))
}

type batchResponse struct {
	Message    string           `json:"message"`
	SavedCount int              `json:"saved_count"`
	Saved      []map[string]int `json:"saved"`
}

type batchErrorResponse struct {
	Error  string         `json:"error"`
	Errors []entryProblem `json:"errors"`
}

func decodeInto(t *testing.T, rec *httptest.ResponseRecorder, target interface{}) {
	t.Helper()
	if err := json.NewDecoder(rec.Body).Decode(target); err != nil {
		t.Fatalf("could not decode the response %q: %v", strings.TrimSpace(rec.Body.String()), err)
	}
}

// TestSaveResultsBatchSavesAWholeSheet is the case the change exists for: a
// whole class's marks in one request, all of them written.
//
// It also pins the arithmetic. Total, grade and remark are computed here, not
// taken from the request, so a batch cannot carry a grade that contradicts its
// own scores -- the browser sends only CA and exam.
func TestSaveResultsBatchSavesAWholeSheet(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10, 11)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"}, rosterStudent{102, "RCC/0002"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"}, classSubject{11, "English Language"})

	mock.ExpectBegin()
	expectSavedRow(mock, 101, "RCC/0001", "Mathematics", 25, 55, 80, "A", "Excellent")
	expectSavedRow(mock, 101, "RCC/0001", "English Language", 18, 40, 58, "C", "Good")
	expectSavedRow(mock, 102, "RCC/0002", "Mathematics", 30, 70, 100, "A", "Excellent")
	expectSavedRow(mock, 102, "RCC/0002", "English Language", 0, 0, 0, "E", "Fail")
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 25, ExamScore: 55},
		scoreEntry{StudentID: 101, SubjectID: 11, CAScore: 18, ExamScore: 40},
		scoreEntry{StudentID: 102, SubjectID: 10, CAScore: 30, ExamScore: 70},
		scoreEntry{StudentID: 102, SubjectID: 11, CAScore: 0, ExamScore: 0},
	)))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	var body batchResponse
	decodeInto(t, rec, &body)
	if body.SavedCount != 4 {
		t.Errorf("saved_count = %d, want 4", body.SavedCount)
	}
	if len(body.Saved) != 4 {
		t.Fatalf("saved list has %d entries, want 4 -- the grid marks cells from this list, so a "+
			"short one leaves cells looking unsaved that were", len(body.Saved))
	}
	if body.Saved[0]["student_id"] != 101 || body.Saved[0]["subject_id"] != 10 {
		t.Errorf("first saved entry is %v, want student 101 subject 10", body.Saved[0])
	}
	if body.Saved[3]["student_id"] != 102 || body.Saved[3]["subject_id"] != 11 {
		t.Errorf("last saved entry is %v, want student 102 subject 11", body.Saved[3])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the database was not touched as expected: %v", err)
	}
}

// TestSaveResultsBatchAcceptsABlankCellAsZero records the decision that a zero
// is a mark, not a missing value.
//
// Every cell in this grid is required -- CA out of 30 and exam out of 70 -- so a
// student who genuinely scored nothing posts 0/0. Rejecting that as "missing"
// would make it impossible to record a legitimate zero, which is why the
// validation is a range check and not a presence check.
func TestSaveResultsBatchAcceptsABlankCellAsZero(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	mock.ExpectBegin()
	expectSavedRow(mock, 101, "RCC/0001", "Mathematics", 0, 0, 0, "E", "Fail")
	mock.ExpectCommit()

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 0, ExamScore: 0},
	)))

	if rec.Code != http.StatusOK {
		t.Fatalf("a zero score was rejected with %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the database was not touched as expected: %v", err)
	}
}

// TestSaveResultsBatchRejectsAnOutOfRangeScore checks the CA and exam bounds are
// enforced by the server, not only by the input's max attribute -- and that a
// rejected batch writes nothing at all.
//
// No Begin is queued, so ExpectationsWereMet passing is the proof that the
// transaction was never opened.
func TestSaveResultsBatchRejectsAnOutOfRangeScore(t *testing.T) {
	cases := []struct {
		name  string
		entry scoreEntry
		want  string
	}{
		{"CA above 30", scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 31, ExamScore: 40}, "CA"},
		{"CA below 0", scoreEntry{StudentID: 101, SubjectID: 10, CAScore: -1, ExamScore: 40}, "CA"},
		{"exam above 70", scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 71}, "exam"},
		{"exam below 0", scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: -0.5}, "exam"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, mock := newBatchTestHandler(t)

			expectActiveSession(mock)
			expectTeacherAuthorized(mock, 10)
			expectResultContext(mock)
			expectNotPublished(mock)
			expectRoster(mock, rosterStudent{101, "RCC/0001"})
			expectClassSubjects(mock, classSubject{10, "Mathematics"})

			rec := httptest.NewRecorder()
			handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t, tc.entry)))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
			}

			var body batchErrorResponse
			decodeInto(t, rec, &body)
			if len(body.Errors) != 1 {
				t.Fatalf("expected 1 reported problem, got %d: %v", len(body.Errors), body.Errors)
			}
			if !strings.Contains(body.Errors[0].Message, tc.want) {
				t.Errorf("problem message %q does not mention %q", body.Errors[0].Message, tc.want)
			}
			if !strings.Contains(body.Error, "Nothing was changed") {
				t.Errorf("a rejected batch must say nothing was written; the message was %q", body.Error)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("a rejected batch touched the database: %v", err)
			}
		})
	}
}

// TestSaveResultsBatchRejectsAStudentFromAnotherClass covers the hole that was
// open before this change: the old save looked a student up by ID alone, so a
// request naming a student in another class wrote a result row for them under
// this class's name -- marks on someone who was never in the room.
func TestSaveResultsBatchRejectsAStudentFromAnotherClass(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10)
	expectResultContext(mock)
	expectNotPublished(mock)
	// The class roster does not contain the student the request names.
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
		scoreEntry{StudentID: 999, SubjectID: 10, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	var body batchErrorResponse
	decodeInto(t, rec, &body)
	if len(body.Errors) != 1 {
		t.Fatalf("expected only the foreign student to be reported, got %d: %v", len(body.Errors), body.Errors)
	}
	if body.Errors[0].StudentID != 999 {
		t.Errorf("reported student %d, want 999", body.Errors[0].StudentID)
	}
	if body.Errors[0].Index != 1 {
		t.Errorf("reported index %d, want 1 -- the grid highlights rows by this", body.Errors[0].Index)
	}

	// The valid entry in the same batch must NOT have been written: one bad
	// entry rejects the batch rather than silently shrinking it.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a rejected batch touched the database: %v", err)
	}
}

// TestSaveResultsBatchRejectsASubjectTheClassDoesNotOffer stops a score being
// filed under a subject the class does not take -- which would produce a result
// row that the review screen and the student's own page would both faithfully
// display, under a subject that appears on no timetable.
func TestSaveResultsBatchRejectsASubjectTheClassDoesNotOffer(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 77)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 77, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	var body batchErrorResponse
	decodeInto(t, rec, &body)
	if len(body.Errors) != 1 || !strings.Contains(body.Errors[0].Message, "not offered") {
		t.Fatalf("expected the subject to be reported as not offered, got %v", body.Errors)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a rejected batch touched the database: %v", err)
	}
}

// TestSaveResultsBatchRejectsADuplicateCell covers a repeat of the same
// (student, subject) pair inside one batch.
//
// This is refused rather than last-wins because the upsert would otherwise take
// whichever came last and drop the other silently -- the exact quiet loss this
// whole change exists to prevent, and one the caller would have no way to
// notice.
func TestSaveResultsBatchRejectsADuplicateCell(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 25, ExamScore: 45},
	)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	var body batchErrorResponse
	decodeInto(t, rec, &body)
	if len(body.Errors) != 1 {
		t.Fatalf("expected 1 reported problem (the second occurrence), got %d: %v", len(body.Errors), body.Errors)
	}
	if body.Errors[0].Index != 1 {
		t.Errorf("reported index %d, want 1", body.Errors[0].Index)
	}
	if !strings.Contains(body.Errors[0].Message, "twice") {
		t.Errorf("problem message %q does not explain the duplicate", body.Errors[0].Message)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a rejected batch touched the database: %v", err)
	}
}

// TestSaveResultsBatchReportsEveryProblemAtOnce pins the concession the
// all-or-nothing rule makes to usability.
//
// One bad mark blocking a whole class is a real cost, so the response carries
// every offending entry rather than stopping at the first. The order matters as
// much as the count: the grid highlights rows top to bottom from this list.
func TestSaveResultsBatchReportsEveryProblemAtOnce(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	// The teacher holds both subjects, so the batch clears authorization and it is
	// validation that has to report every problem. That ordering is the point of
	// this test: an unauthorized subject is refused as a whole, without a
	// row-by-row account of a sheet the caller had no business sending.
	expectTeacherAuthorized(mock, 10, 77)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 999, SubjectID: 10, CAScore: 20, ExamScore: 40},
		scoreEntry{StudentID: 101, SubjectID: 77, CAScore: 20, ExamScore: 40},
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 31, ExamScore: 40},
	)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	var body batchErrorResponse
	decodeInto(t, rec, &body)
	if len(body.Errors) != 3 {
		t.Fatalf("expected all 3 problems in one response, got %d: %v", len(body.Errors), body.Errors)
	}
	for i, problem := range body.Errors {
		if problem.Index != i {
			t.Errorf("problem %d reports index %d; the list must follow submission order", i, problem.Index)
		}
	}
	if !strings.Contains(body.Error, "3 score(s)") {
		t.Errorf("the summary message %q does not say how many entries failed", body.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a rejected batch touched the database: %v", err)
	}
}

// TestSaveResultsBatchRollsBackWhenAWriteFails is the transaction test.
//
// A batch that half-applied is the worst outcome available: the review screen
// reports a student's result as complete or not from what is in the results
// table, so a partial write leaves a class looking finished at a glance while
// some marks are missing, with no record of which. The handler must therefore
// stop at the first failed row and roll the transaction back.
//
// ExpectRollback being queued and met, with no ExpectCommit, is what proves it.
func TestSaveResultsBatchRollsBackWhenAWriteFails(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"}, rosterStudent{102, "RCC/0002"}, rosterStudent{103, "RCC/0003"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	mock.ExpectBegin()
	expectSavedRow(mock, 101, "RCC/0001", "Mathematics", 20, 40, 60, "C", "Good")
	// The second write fails, as it would on a constraint violation or a
	// connection dropped mid-transaction.
	mock.ExpectExec("INSERT INTO results").
		WithArgs(102, "RCC/0002", "Mathematics", float64(20), float64(40), float64(60), "C", "Good",
			batchTermName, batchSessionName, batchClassName, batchAuthorLabel).
		WillReturnError(errors.New("deadlock detected"))
	mock.ExpectRollback()

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
		scoreEntry{StudentID: 102, SubjectID: 10, CAScore: 20, ExamScore: 40},
		scoreEntry{StudentID: 103, SubjectID: 10, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	// The response must not read as success. A caller that saw "saved" here
	// would leave the page believing the class was recorded.
	var body batchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err == nil && body.SavedCount != 0 {
		t.Errorf("a failed batch reported saved_count = %d", body.SavedCount)
	}

	// ExpectationsWereMet is the evidence: Begin and one Exec were issued, the
	// second Exec failed, Rollback followed, and Commit never happened. The
	// third entry was never attempted.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the transaction was not rolled back as expected: %v", err)
	}
}

// TestSaveResultsBatchPinsATeacherToTheActiveSession checks the session policy
// survives the batch path.
//
// A teacher may not choose which term they are writing into: the school
// activates one, and whatever session_id the request claims is discarded. This
// is asserted by the queries themselves -- batchSessionID is what the context
// lookup is expected to receive, and the id the request sent (99) is never
// looked up at all.
func TestSaveResultsBatchPinsATeacherToTheActiveSession(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	// The active session, which is what the handler must substitute.
	mock.ExpectQuery("FROM academic_sessions WHERE status").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(batchSessionID, batchSessionName))
	expectTeacherAuthorized(mock, 10)
	expectResultContext(mock)
	expectNotPublished(mock)
	expectRoster(mock, rosterStudent{101, "RCC/0001"})
	expectClassSubjects(mock, classSubject{10, "Mathematics"})

	mock.ExpectBegin()
	expectSavedRow(mock, 101, "RCC/0001", "Mathematics", 20, 40, 60, "C", "Good")
	mock.ExpectCommit()

	const claimedSession = 99
	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBodyForSession(t, claimedSession,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected the batch to be saved against the active session, got %d: %s",
			rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the session policy was not applied as expected: %v", err)
	}
}

// TestSaveResultsBatchRefusesWhenNoSessionIsActive checks the teacher path fails
// closed: with no active session there is nowhere legitimate to write, so the
// request is refused rather than falling back to whatever it asked for.
func TestSaveResultsBatchRefusesWhenNoSessionIsActive(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	mock.ExpectQuery("FROM academic_sessions WHERE status").
		WillReturnError(errNoActiveSession)

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a refused batch touched the database: %v", err)
	}
}

// TestSaveResultsBatchRejectsAnUnknownClass checks a bogus class ID is refused
// before anything is written, rather than part way through.
func TestSaveResultsBatchRejectsAnUnknownClass(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	expectActiveSession(mock)
	expectTeacherAuthorized(mock, 10)
	// The class does not exist, so resolving its name is what refuses the batch.
	mock.ExpectQuery("SELECT name FROM classes WHERE id").
		WithArgs(batchClassID).
		WillReturnError(errNoSuchRow)

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a refused batch touched the database: %v", err)
	}
}

// TestSaveResultsBatchRefusesAnUnauthenticatedCall checks the handler does not
// rely on the route guard alone to know who is writing.
func TestSaveResultsBatchRefusesAnUnauthenticatedCall(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "", "", batchBody(t,
		scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 40},
	)))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an unauthenticated call touched the database: %v", err)
	}
}

// TestSaveResultsBatchRefusesAnEmptySheet checks an empty batch is refused
// rather than reported as a successful save of nothing -- a page that showed
// "Saved" after clearing the grid would be telling the teacher their marks were
// recorded when they were not.
func TestSaveResultsBatchRefusesAnEmptySheet(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an empty batch touched the database: %v", err)
	}
}

// TestSaveResultsBatchRefusesAnOversizedSheet checks the bound on a single batch
// is enforced, so an authenticated caller cannot make the server hold an
// arbitrary amount of work while it validates.
func TestSaveResultsBatchRefusesAnOversizedSheet(t *testing.T) {
	handler, mock := newBatchTestHandler(t)

	entries := make([]scoreEntry, 0, maxBatchEntries+1)
	for i := 0; i <= maxBatchEntries; i++ {
		entries = append(entries, scoreEntry{StudentID: 101, SubjectID: 10, CAScore: 10, ExamScore: 20})
	}

	rec := httptest.NewRecorder()
	handler.SaveResultsBatch(rec, batchCall(t, "teacher", batchUserID, batchBody(t, entries...)))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	var body map[string]string
	decodeInto(t, rec, &body)
	if !strings.Contains(body["error"], "at most") {
		t.Errorf("the rejection message %q does not state the limit", body["error"])
	}
	// The size check runs before any lookup, so nothing was read either.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an oversized batch touched the database: %v", err)
	}
}

// TestValidateBatchEntries exercises the validator directly.
//
// It is separated from the handler tests because it is pure: it reads only the
// roster and subject maps it is handed, so each rule can be stated as a row in a
// table rather than as a database expectation.
func TestValidateBatchEntries(t *testing.T) {
	roster := map[int]string{101: "RCC/0001", 102: "RCC/0002"}
	subjects := map[int]string{10: "Mathematics", 11: "English Language"}

	cases := []struct {
		name    string
		entries []scoreEntry
		want    int // number of problems expected
	}{
		{
			name: "a clean sheet has no problems",
			entries: []scoreEntry{
				{StudentID: 101, SubjectID: 10, CAScore: 30, ExamScore: 70},
				{StudentID: 102, SubjectID: 11, CAScore: 0, ExamScore: 0},
			},
		},
		{
			name:    "a missing student id",
			entries: []scoreEntry{{StudentID: 0, SubjectID: 10}},
			want:    1,
		},
		{
			name:    "a student in another class",
			entries: []scoreEntry{{StudentID: 999, SubjectID: 10}},
			want:    1,
		},
		{
			name:    "a missing subject id",
			entries: []scoreEntry{{StudentID: 101, SubjectID: 0}},
			want:    1,
		},
		{
			name:    "a subject the class does not take",
			entries: []scoreEntry{{StudentID: 101, SubjectID: 12}},
			want:    1,
		},
		{
			name:    "CA one mark over the limit",
			entries: []scoreEntry{{StudentID: 101, SubjectID: 10, CAScore: 30.5}},
			want:    1,
		},
		{
			name:    "exam one mark over the limit",
			entries: []scoreEntry{{StudentID: 101, SubjectID: 10, ExamScore: 70.5}},
			want:    1,
		},
		{
			name: "the same cell twice",
			entries: []scoreEntry{
				{StudentID: 101, SubjectID: 10, CAScore: 10, ExamScore: 10},
				{StudentID: 101, SubjectID: 10, CAScore: 20, ExamScore: 20},
			},
			want: 1,
		},
		{
			// A duplicate is not reported twice for the same row: the copy that
			// introduced it is the one named.
			name: "a duplicate alongside other faults",
			entries: []scoreEntry{
				{StudentID: 101, SubjectID: 10, CAScore: 10, ExamScore: 10},
				{StudentID: 101, SubjectID: 10, CAScore: 99, ExamScore: 99},
				{StudentID: 999, SubjectID: 10},
			},
			want: 2,
		},
		{
			// Two students may each have a score for the same subject; the
			// duplicate rule is per student, not per subject.
			name: "the same subject for different students is not a duplicate",
			entries: []scoreEntry{
				{StudentID: 101, SubjectID: 10, CAScore: 10, ExamScore: 10},
				{StudentID: 102, SubjectID: 10, CAScore: 10, ExamScore: 10},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			problems := validateBatchEntries(tc.entries, roster, subjects)
			if len(problems) != tc.want {
				t.Fatalf("got %d problems, want %d: %v", len(problems), tc.want, problems)
			}
			for _, problem := range problems {
				if problem.Message == "" {
					t.Error("a problem was reported with no message, so the grid has nothing to show the user")
				}
			}
		})
	}
}
